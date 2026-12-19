package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/rigwatch/internal"
)

// newTestServer builds a Server with no hosts — enough to exercise the
// dashboard and settings routes without any SSH machinery.
func newTestServer(interval time.Duration, bind string) *Server {
	return NewServer(nil, interval, 8080, bind)
}

func TestDashboardServesHTML(t *testing.T) {
	s := newTestServer(5*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	s.handleDashboard(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<html") {
		t.Errorf("dashboard body does not look like HTML")
	}
}

func TestDashboardSecurityHeaders(t *testing.T) {
	s := newTestServer(5*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	s.handleDashboard(rec, req)

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
		t.Errorf("Content-Security-Policy = %q, want default-src 'self'", got)
	}
}

// refreshMS extracts the rendered value, tolerating html/template's whitespace
// padding around the integer.
var refreshMS = regexp.MustCompile(`const REFRESH_MS\s*=\s*(\d+)\s*;`)

func dashboardRefreshMS(t *testing.T, body string) string {
	t.Helper()
	m := refreshMS.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("REFRESH_MS not found in dashboard body")
	}
	return m[1]
}

func TestDashboardRefreshFloor(t *testing.T) {
	// A sub-second collection interval (legal for the CLI) must not collapse
	// the browser refresh to a 0 ms spin against the unauthenticated API.
	s := newTestServer(50*time.Millisecond, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	s.handleDashboard(rec, req)

	if got := dashboardRefreshMS(t, rec.Body.String()); got != "250" {
		t.Errorf("refresh = %s ms, want 250 ms floor", got)
	}
}

func TestDashboardRefreshSeconds(t *testing.T) {
	// Whole-second intervals pass through unchanged.
	s := newTestServer(2*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	s.handleDashboard(rec, req)

	if got := dashboardRefreshMS(t, rec.Body.String()); got != "2000" {
		t.Errorf("refresh = %s ms, want 2000", got)
	}
}

func TestDashboardRejectsOtherPaths(t *testing.T) {
	s := newTestServer(5*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	rec := httptest.NewRecorder()

	s.handleDashboard(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for non-root path", rec.Code)
	}
}

func TestSettingsServesJSON(t *testing.T) {
	s := newTestServer(5*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()

	s.handleSettings(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("settings body is not valid JSON: %v", err)
	}
	// The whole point of /api/settings is that thresholds come from the same
	// source that drives TUI alerting — assert the shape, not the numbers.
	if _, ok := payload["thresholds"]; !ok {
		t.Errorf("settings payload missing thresholds key")
	}
	if _, ok := payload["default_theme"]; !ok {
		t.Errorf("settings payload missing default_theme key")
	}
}

// stalledWriter is a client that stops reading: Write blocks until released.
type stalledWriter struct {
	header  http.Header
	writing chan struct{}
	release chan struct{}
}

func (w *stalledWriter) Header() http.Header { return w.header }
func (w *stalledWriter) WriteHeader(int)     {}
func (w *stalledWriter) Write(p []byte) (int, error) {
	select {
	case w.writing <- struct{}{}:
	default:
	}
	<-w.release
	return len(p), nil
}

func TestHostsStalledClientDoesNotBlockCollectors(t *testing.T) {
	s := NewServer([]internal.SSHHost{{Name: "box"}}, 5*time.Second, 8080, "127.0.0.1")
	w := &stalledWriter{header: http.Header{}, writing: make(chan struct{}, 1), release: make(chan struct{})}

	handlerDone := make(chan struct{})
	go func() {
		defer close(handlerDone)
		s.handleHosts(w, httptest.NewRequest(http.MethodGet, "/api/hosts", nil))
	}()
	<-w.writing // the response is now stuck in the client's socket

	// A collector storing a fresh sample takes the write lock.
	locked := make(chan struct{})
	go func() {
		s.mu.Lock()
		close(locked)
		s.mu.Unlock()
	}()

	select {
	case <-locked:
	case <-time.After(2 * time.Second):
		t.Errorf("collector blocked behind a client that stopped reading /api/hosts")
	}

	close(w.release)
	<-handlerDone
}

func TestNetworkRatesComeFromConsecutiveSamples(t *testing.T) {
	st := &hostState{}
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	// Collection only yields the cumulative /proc/net/dev counters.
	st.setSample(&internal.SystemInfo{Network: []internal.NetworkInfo{{Name: "eth0", RXBytes: 1000, TXBytes: 500}}}, start)
	st.setSample(&internal.SystemInfo{Network: []internal.NetworkInfo{{Name: "eth0", RXBytes: 5000, TXBytes: 1500}}}, start.Add(2*time.Second))

	got := st.info.Network[0]
	if got.RXBps != 2000 || got.TXBps != 500 {
		t.Fatalf("eth0 rates = %d rx, %d tx bytes/s; want 2000, 500", got.RXBps, got.TXBps)
	}
}

func TestListenAddr(t *testing.T) {
	tests := []struct {
		bind          string
		wantAddr      string
		allInterfaces bool
	}{
		{bind: "127.0.0.1", wantAddr: "127.0.0.1:8080"},
		{bind: "0.0.0.0", wantAddr: "0.0.0.0:8080", allInterfaces: true},
		{bind: "::1", wantAddr: "[::1]:8080"},
		{bind: "[::1]", wantAddr: "[::1]:8080"},
		{bind: "::", wantAddr: "[::]:8080", allInterfaces: true},
		{bind: "dashboard.lan", wantAddr: "dashboard.lan:8080"},
	}
	for _, tt := range tests {
		addr, allInterfaces := newTestServer(5*time.Second, tt.bind).listenAddr()
		if addr != tt.wantAddr || allInterfaces != tt.allInterfaces {
			t.Errorf("listenAddr(%q) = %q, all interfaces %v; want %q, %v", tt.bind, addr, allInterfaces, tt.wantAddr, tt.allInterfaces)
		}
	}
}

func TestHostsEmptyList(t *testing.T) {
	s := newTestServer(5*time.Second, "127.0.0.1")
	req := httptest.NewRequest(http.MethodGet, "/api/hosts", nil)
	rec := httptest.NewRecorder()

	s.handleHosts(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	// No hosts configured → still a valid JSON array.
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("hosts body = %q, want []", body)
	}
}
