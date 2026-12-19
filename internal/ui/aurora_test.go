package ui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func withTrueColor(t *testing.T) {
	t.Helper()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
}

// richInfo is a busy workstation sample: every panel has something to draw.
func richInfo(seed, gpus int) *internal.SystemInfo {
	f := float64(seed)
	cores := make([]internal.CPUCoreInfo, 32)
	for i := range cores {
		cores[i] = internal.CPUCoreInfo{Index: i, UsagePercent: 50 + 48*math.Sin(float64(i)*0.7+f)}
	}
	var gs []internal.GPUInfo
	for i := range gpus {
		gs = append(gs, internal.GPUInfo{
			Index: strconv.Itoa(i), Name: "NVIDIA GeForce RTX 4090",
			VRAMTotal: 24564, VRAMUsed: 4000 + (i*5300+seed*900)%19000,
			Utilization: (37*i + 61 + seed*13) % 101, PowerDraw: 120 + (i*67)%300, PowerLimit: 450,
			Temperature: 52 + (i*9+seed*5)%34, ClockMHz: 2400, MaxClockMHz: 2600,
		})
	}
	return &internal.SystemInfo{
		CPU:    internal.CPUInfo{Model: "AMD Ryzen Threadripper PRO 5975WX 32-Cores", Count: "32", Usage: "63.4%", UsagePercent: 63.4 + f, Cores: cores, FreqMHz: 3900, MaxFreqMHz: 4500},
		GPUs:   gs,
		RAM:    internal.RAMInfo{Total: 257000, Used: 171000 + seed*9000, UsagePercent: 66.5 + f*3.5},
		Swap:   internal.SwapInfo{Total: 16000, Used: 2100, UsagePercent: 13.1},
		Uptime: 13*24*time.Hour + 5*time.Hour,
		Disk: []internal.DiskInfo{
			{Device: "/dev/nvme0n1p2", Size: "1.8T", Used: "1.1T", UsagePercent: "62%", MountPoint: "/"},
			{Device: "/dev/nvme1n1", Size: "3.6T", Used: "2.6T", UsagePercent: "71%", MountPoint: "/data"},
			{Device: "/dev/sda1", Size: "14T", Used: "4.1T", UsagePercent: "29%", MountPoint: "/mnt/archive"},
		},
		Temps: []internal.TemperatureInfo{{Name: "CPU Package", Celsius: 58}, {Name: "nvme0", Celsius: 44}, {Name: "nvme1", Celsius: 52.5}},
		Network: []internal.NetworkInfo{
			{Name: "enp5s0", RXBps: 48_300_000, TXBps: 3_120_000},
			{Name: "wg0", RXBps: 220_000, TXBps: 1_410_000},
			{Name: "docker0", RXBps: 1200, TXBps: 800},
		},
		Processes: []internal.ProcessInfo{
			{PID: 48211, Command: "python train.py", CPUPercent: 812.4, MemPercent: 22.1},
			{PID: 1934, Command: "ollama runner", CPUPercent: 301.0, MemPercent: 9.4},
			{PID: 77120, Command: "ffmpeg", CPUPercent: 188.7, MemPercent: 1.2},
			{PID: 2210, Command: "postgres", CPUPercent: 41.3, MemPercent: 4.8},
			{PID: 901, Command: "dockerd", CPUPercent: 12.0, MemPercent: 0.9},
			{PID: 3312, Command: "node server.js", CPUPercent: 7.5, MemPercent: 2.2},
			{PID: 1, Command: "systemd", CPUPercent: 0.3, MemPercent: 0.1},
			{PID: 612, Command: "sshd", CPUPercent: 0.1, MemPercent: 0.1},
		},
		GPUProcs: []internal.GPUProcessInfo{
			{GPU: "0", PID: 48211, Name: "python", VRAMMB: 18211, UtilPct: 97},
			{GPU: "1", PID: 1934, Name: "ollama", VRAMMB: 9120, UtilPct: 44},
			{GPU: "0", PID: 2987, Name: "Xorg", VRAMMB: 312, UtilPct: 1},
		},
		Load: internal.LoadInfo{Load1: 21.4, Load5: 18.9, Load15: 12.2, Running: 24, Total: 1432},
		DiskIO: []internal.DiskIOInfo{
			{Device: "nvme0n1", ReadBps: 412_000_000, WriteBps: 88_000_000},
			{Device: "nvme1n1", ReadBps: 2_100_000, WriteBps: 310_000_000},
			{Device: "sda", ReadBps: 0, WriteBps: 12000},
		},
		Fans: []internal.FanInfo{{Name: "CPU Fan", RPM: 1420}, {Name: "Chassis 1", RPM: 980}, {Name: "Pump", RPM: 2710}},
	}
}

func richHistory(seed int) metricHistory {
	h := metricHistory{Fans: map[string][]float64{}}
	f := float64(seed)
	for i := range metricHistoryLimit {
		x := float64(i)
		h.CPU = append(h.CPU, clamp01(0.55+0.3*math.Sin(x*0.13+f)+0.18*math.Sin(x*0.41))*100)
		h.GPU = append(h.GPU, clamp01(0.7+0.3*math.Sin(x*0.09+f*2)+0.1*math.Sin(x*0.6))*100)
		h.VRAM = append(h.VRAM, 40+30*clamp01(x/100)+5*math.Sin(x*0.2))
		h.RAM = append(h.RAM, 50+20*clamp01(x/112)+3*math.Sin(x*0.3+f))
		h.Temp = append(h.Temp, 60+14*math.Sin(x*0.08+f))
		rx := math.Max(0, 30e6*(0.5+0.5*math.Sin(x*0.17+f))*(0.6+0.4*math.Sin(x*0.05)))
		tx := math.Max(0, 6e6*(0.5+0.5*math.Sin(x*0.23+1+f)))
		h.NetRX = append(h.NetRX, rx)
		h.NetTX = append(h.NetTX, tx)
		h.Network = append(h.Network, (rx+tx)/1.3e6)
		for _, fan := range []string{"CPU Fan", "Chassis 1", "Pump"} {
			h.Fans[fan] = append(h.Fans[fan], 1200+600*math.Sin(x*0.1+float64(len(fan))))
		}
	}
	return h
}

// richModel is a connected dashboard of n busy hosts in a width x height
// terminal. Host 0 is in warning, host 1 is critical, the rest are healthy.
func richModel(n, width, height int) Model {
	names := []string{"atlas-01", "titan-gpu", "nova-build", "vega-db", "orion-edge", "lyra"}
	var hosts []internal.SSHHost
	for i := range n {
		hosts = append(hosts, internal.SSHHost{Name: names[i%len(names)], Hostname: fmt.Sprintf("10.0.4.%d", 20+i), User: "allie", Port: "22", Managed: i%2 == 0})
	}
	m := InitialModelWithHosts(hosts, hosts, 5*time.Second)
	m.settings = DefaultSettings()
	m.animationFrame = 7
	for i, h := range hosts {
		m.clients[h.Name] = &internal.SSHClient{}
		info := richInfo(i, []int{4, 1, 2, 0, 1, 0}[i%6])
		switch i {
		case 0:
			info.Disk[1].UsagePercent, info.Disk[1].Used = "89%", "3.2T"
			info.Temps[0].Celsius = 71.5
		case 1:
			info.CPU.UsagePercent, info.CPU.Usage = 97.2, "97.2%"
			info.GPUs[0].Temperature = 93
		}
		m.sysInfos[h.Name] = info
		m.lastUpdates[h.Name] = time.Date(2026, 12, 19, 14, 2, 11, 0, time.UTC)
		m.metricHistories[h.Name] = richHistory(i)
		m.trackAlertOnsets(h.Name, info)
	}
	m.screen = ScreenDashboard
	sized, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return sized.(Model)
}

func assertBlock(t *testing.T, what, block string, width, height int) {
	t.Helper()
	lines := strings.Split(block, "\n")
	if len(lines) != height {
		t.Fatalf("%s is %d lines tall, want %d:\n%s", what, len(lines), height, stripANSI(block))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != width {
			t.Fatalf("%s line %d is %d columns, want %d: %q", what, i, w, width, stripANSI(line))
		}
	}
}

func TestAuroraFramesKeepThePanelSizeContract(t *testing.T) {
	withTrueColor(t)
	body := "short\na body line that is far too long to fit inside a forty-four column panel frame\n\x1b[38;2;1;2;3mstyled\x1b[0m"
	for _, sev := range []Severity{SevOK, SevWarn, SevCrit} {
		assertBlock(t, "panel", auroraPanel("CPU LOAD", "32c", body, 44, sev), 44, 5)
		assertBlock(t, "tile", auroraTile("◈ atlas", "● live", body, 44, sev, true), 44, 5)
	}
	// A title or readout that does not fit is trimmed or dropped, never allowed
	// to push the frame wider.
	assertBlock(t, "crowded panel", auroraPanel("A VERY LONG PANEL TITLE INDEED", "and a long readout too", "x", 24, SevOK), 24, 3)

	if got := stripANSI(auroraPanel("CPU LOAD", "32c", "x", 44, SevOK)); !strings.Contains(got, "CPU LOAD") || !strings.Contains(got, "32c") {
		t.Fatalf("panel lost its title or readout:\n%s", got)
	}
	if got := stripANSI(auroraPanel("CPU LOAD", "", "x", 44, SevOK)); strings.ContainsAny(got, "▲■") {
		t.Fatalf("nominal panel carries a severity marker:\n%s", got)
	}
	if !strings.Contains(stripANSI(auroraPanel("CPU LOAD", "", "x", 44, SevWarn)), "▲") ||
		!strings.Contains(stripANSI(auroraPanel("CPU LOAD", "", "x", 44, SevCrit)), "■") {
		t.Fatal("alerting panels must carry their marker, so severity reads without color")
	}
}

func TestAuroraOnlyAnimatesCriticalFrames(t *testing.T) {
	withTrueColor(t)
	t.Cleanup(func() { activeFrame = 0 })
	render := func(sev Severity, frame int) string {
		activeFrame = frame
		return auroraPanel("CPU LOAD", "", "body", 40, sev)
	}
	if render(SevOK, 0) != render(SevOK, 4) || render(SevWarn, 0) != render(SevWarn, 4) {
		t.Fatal("a panel that is not critical must be static, or an idle dashboard repaints every tick")
	}
	if render(SevCrit, 0) == render(SevCrit, 4) {
		t.Fatal("critical panel did not pulse")
	}
}

func TestAuroraHeroIsThreeLinesAndNeverWiderThanTheTerminal(t *testing.T) {
	withTrueColor(t)
	activeToast, activeNotice = "style: aurora", "↑ Update available! v0.0.22 → v0.0.23"
	t.Cleanup(func() { activeToast, activeNotice = "", "" })

	info := heroInfo{
		Stats:  []string{"v0.0.22", "refreshed 14:02:11", "up 13d 5h", "interval 5s"},
		Keys:   dashboardKeys(keyHint{Key: "n", Label: "next"}, keyHint{Key: "g", Label: "grid"}, keyHint{Key: "s", Label: "shell"}),
		Status: "✓ layout saved (4 hosts)",
	}
	for _, width := range []int{40, 64, 80, 120, 240} {
		lines := strings.Split(auroraHero("RIGWATCH // a-host-with-a-rather-long-name [2/12]", info, width, 3), "\n")
		if len(lines) != 3 {
			t.Fatalf("width %d: hero is %d lines, want 3", width, len(lines))
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > width {
				t.Fatalf("width %d: hero line %d is %d columns: %q", width, i, w, stripANSI(line))
			}
		}
		// However many hints are dropped, the way out stays on screen.
		if keys := stripANSI(lines[1]); !strings.Contains(keys, "quit") {
			t.Fatalf("width %d: key row lost quit: %q", width, keys)
		}
	}
}

func TestAuroraBarAlwaysShowsANonZeroReading(t *testing.T) {
	withTrueColor(t)
	th := Threshold{Warn: 85, Crit: 95}
	for _, glyphs := range [][2]string{{"█", "░"}, {"━", "─"}, {"▄", "▁"}} {
		for _, pct := range []float64{0, 0.4, 50, 100, 140} {
			if w := lipgloss.Width(auroraBar(pct, 30, th, glyphs[0], glyphs[1])); w != 30 {
				t.Fatalf("bar at %v%% is %d columns, want 30", pct, w)
			}
		}
	}
	if auroraBar(0, 30, th, "█", "░") == auroraBar(0.4, 30, th, "█", "░") {
		t.Fatal("a 0.4% reading drew the same bar as 0%")
	}
	// The fill's leading edge is the reading's color, whatever the bar's length.
	if auroraBar(20, 30, th, "█", "░") == auroraBar(20, 30, Threshold{Warn: 10, Crit: 15}, "█", "░") {
		t.Fatal("bar color ignores the threshold")
	}
}

func TestAuroraTrendIsAHeightColoredAreaGraph(t *testing.T) {
	withTrueColor(t)
	th := Threshold{Warn: 70, Crit: 90}
	ramp := []float64{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 100}
	for _, rows := range []int{1, 3, 6} {
		assertBlock(t, "trend", auroraTrend(ramp, 20, rows, th), 20, rows)
		assertBlock(t, "empty trend", auroraTrend(nil, 20, rows, th), 20, rows)
	}
	// A column that reaches the top is cool at its foot and hot at its tip.
	lines := strings.Split(auroraTrend([]float64{100, 100}, 1, 3, th), "\n")
	if lines[0] == lines[2] {
		t.Fatalf("top and bottom rows of a full column share a color: %q", lines[0])
	}
	// An idle series still shows its axis rather than nothing.
	if !containsBraille(stripANSI(auroraTrend([]float64{0, 0, 0}, 8, 2, th))) {
		t.Fatal("idle trend drew no baseline")
	}
}

func TestMirroredGraphScalesEachDirectionToItsOwnPeak(t *testing.T) {
	withTrueColor(t)
	rx := []float64{50e6, 50e6, 50e6, 50e6}
	tx := []float64{20e3, 20e3, 20e3, 20e3} // 2500x quieter than rx
	got := renderMirroredGraph(rx, tx, 4, 2)
	assertBlock(t, "mirrored graph", got, 4, 4)
	// On a shared scale the upload half would be blank.
	lines := strings.Split(stripANSI(got), "\n")
	if !containsBraille(lines[2]) || !containsBraille(lines[3]) {
		t.Fatalf("the quieter direction was flattened to nothing: %q", lines[2:])
	}
}

func TestDialStripDropsDialsThatDoNotFit(t *testing.T) {
	withTrueColor(t)
	activeThresholds = DefaultThresholds()
	info := richInfo(0, 2)

	wide := renderDialStrip(info, 120)
	for _, label := range []string{"CPU", "GPU", "VRAM", "RAM", "TEMP", "DISK", "SWAP"} {
		if !strings.Contains(stripANSI(wide), label) {
			t.Fatalf("wide strip is missing the %s dial:\n%s", label, stripANSI(wide))
		}
	}
	for _, width := range []int{120, 60, 30, 11} {
		strip := renderDialStrip(info, width)
		lines := strings.Split(strip, "\n")
		if len(lines) != dialRows {
			t.Fatalf("width %d: strip is %d rows, want %d", width, len(lines), dialRows)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > width {
				t.Fatalf("width %d: row %d is %d columns", width, i, w)
			}
		}
		if !strings.Contains(stripANSI(strip), "CPU") {
			t.Fatalf("width %d: the CPU dial must be the last to go", width)
		}
	}
	if renderDialStrip(info, 8) != "" {
		t.Fatal("a strip too narrow for one dial should render nothing")
	}
}

func TestDialLightsItsArcUpToTheReading(t *testing.T) {
	withTrueColor(t)
	th := Threshold{Warn: 85, Crit: 95}
	lit := func(pct float64) int {
		track := paintFG(mixRGB(toRGB(panelDimColor), toRGB(mutedColor), 0.25), "x")
		trackSGR := track[:strings.Index(track, "x")]
		rows := dial{label: "CPU", value: "x", percent: pct, t: th}.render()
		return strings.Count(strings.Join(rows[:], ""), "\x1b[38;2;") - strings.Count(strings.Join(rows[:], ""), trackSGR)
	}
	empty, half, full := lit(0), lit(50), lit(100)
	if empty >= half || half >= full {
		t.Fatalf("lit cells at 0/50/100%% = %d/%d/%d, want strictly increasing", empty, half, full)
	}
	for _, row := range (dial{label: "TEMP", value: "100°C", percent: 100, t: th}).render() {
		if w := lipgloss.Width(row); w != dialCols {
			t.Fatalf("dial row is %d columns, want %d: %q", w, dialCols, stripANSI(row))
		}
	}
}

func TestCoreEqualizerFitsAnyCoreCount(t *testing.T) {
	withTrueColor(t)
	for _, n := range []int{1, 4, 16, 32, 64, 128, 256} {
		cores := make([]internal.CPUCoreInfo, n)
		for i := range cores {
			cores[i] = internal.CPUCoreInfo{Index: i, UsagePercent: float64(i * 37 % 101)}
		}
		got := renderCoreEqualizer(cores, 44)
		lines := strings.Split(got, "\n")
		if len(lines)%2 != 0 {
			t.Fatalf("%d cores: %d rows, want pairs", n, len(lines))
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > 44 {
				t.Fatalf("%d cores: row %d is %d columns, want <= 44", n, i, w)
			}
		}
	}
}

func TestStackPanelsNeverCutsAPanel(t *testing.T) {
	a, b, c := "a1\na2\na3", "b1\nb2\nb3\nb4", "c1\nc2"
	if got := stackPanels([]string{a, b, c}, 0); got != a+"\n"+b+"\n"+c {
		t.Fatalf("unlimited stack dropped panels: %q", got)
	}
	// b does not fit in what a leaves, but c does.
	if got := stackPanels([]string{a, b, c}, 5); got != a+"\n"+c {
		t.Fatalf("stack = %q, want a and c whole", got)
	}
	// The first panel stays even when it alone is too tall.
	if got := stackPanels([]string{b, c}, 2); got != b {
		t.Fatalf("stack = %q, want the first panel", got)
	}
}

// TestFramesFitTheTerminal renders every screen in every style at several
// sizes. A frame taller than the terminal is not a cosmetic problem: the
// terminal keeps the tail, so the header scrolls away.
func TestFramesFitTheTerminal(t *testing.T) {
	withTrueColor(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	screens := map[string]func(*Model){
		"dashboard": func(m *Model) { m.screen = ScreenDashboard },
		"grid":      func(m *Model) { m.screen = ScreenQuad },
		"dual":      func(m *Model) { m.screen, m.gridTilesPerPage = ScreenQuad, 2 },
		"overview":  func(m *Model) { m.screen = ScreenOverview },
		"hosts":     func(m *Model) { m.screen = ScreenHostList; m.failedHosts["vega-db"] = errors.New("timeout") },
		"help":      func(m *Model) { m.helpVisible = true },
		"modes":     func(m *Model) { m.openModeMenu() },
		"settings":  func(m *Model) { m.openSettings() },
		"timeline":  func(m *Model) { m.openTimeline() },
		"connecting": func(m *Model) {
			m.screen = ScreenConnecting
			m.sysInfos = map[string]*internal.SystemInfo{}
		},
	}
	sizes := [][2]int{{80, 24}, {100, 30}, {120, 40}, {160, 48}, {200, 56}, {260, 72}}

	for _, style := range StyleNames() {
		for name, enter := range screens {
			for _, size := range sizes {
				m := richModel(6, size[0], size[1])
				m.settings.Style = style
				m.updateInfo = internal.UpdateInfo{Available: true, CurrentVersion: "0.0.22", LatestVersion: "v0.0.23"}
				enter(&m)

				lines := strings.Split(m.View(), "\n")
				if len(lines) > size[1] {
					t.Errorf("%s/%s at %dx%d: frame is %d rows tall", style, name, size[0], size[1], len(lines))
				}
				if !StyleByName(style).Rich {
					continue // the text headers rely on the terminal clipping long lines
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w > size[0] {
						t.Errorf("%s/%s at %dx%d: line %d is %d columns: %q", style, name, size[0], size[1], i, w, stripANSI(line))
						break
					}
				}
			}
		}
	}
}

func TestUpdateNoticeRidesInTheHeader(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, style := range StyleNames() {
		m := richModel(1, 140, 40)
		m.settings.Style = style
		m.updateInfo = internal.UpdateInfo{Available: true, CurrentVersion: "0.0.22", LatestVersion: "v0.0.23"}

		lines := strings.Split(stripANSI(m.View()), "\n")
		if len(lines) > 40 {
			t.Fatalf("%s: frame grew to %d rows with an update available", style, len(lines))
		}
		header := strings.Join(lines[:3], "\n")
		if !strings.Contains(header, "Update available! v0.0.22 → v0.0.23") {
			t.Fatalf("%s: update notice missing from the header:\n%s", style, header)
		}
	}
}

func TestDashboardDrawsTheRichWidgetSet(t *testing.T) {
	withTrueColor(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := richModel(1, 200, 56)
	got := stripANSI(m.View())
	for _, want := range []string{
		"RIGWATCH", "atlas-01", // header
		"CPU LOAD", "GPU", "RAM MATRIX", "NETWORK I/O", "TOP PROCESSES", "TEMPERATURES", // panels
		"SWAP", "DISK", "TEMP", // dial labels
		"4 GPUs", "↓", "↑", "python train.py", // panel readouts and rows
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("single-host view is missing %q:\n%s", want, got)
		}
	}
	// Headline off gives the dial strip's rows back to the panels.
	m.settings.HeadlineMode = HeadlineOff
	if dials, without := strings.Count(got, "\n"), strings.Count(stripANSI(m.View()), "\n"); without > dials {
		t.Fatalf("frame grew from %d to %d rows with the headline off", dials, without)
	}
}

// -- regressions --

func TestTypingAFilterDoesNotTriggerShortcuts(t *testing.T) {
	hosts := testHosts("quark", "alpha")
	m := InitialModel(hosts, time.Second)
	step := func(msg tea.Msg) {
		t.Helper()
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	step(tea.WindowSizeMsg{Width: 100, Height: 30})
	step(key("/"))
	if m.list.FilterState() != list.Filtering {
		t.Fatal("/ did not start filtering")
	}

	// q quit the program, space toggled a host, a opened the add form.
	for _, k := range []string{"q", " ", "a", "?"} {
		step(key(k))
	}
	if got := m.list.FilterInput.Value(); got != "q a?" {
		t.Fatalf("filter text = %q, want %q", got, "q a?")
	}
	if len(m.selectedHosts) != 0 || m.manageMode != manageNone || m.helpVisible || m.screen != ScreenHostList {
		t.Fatalf("a shortcut fired while typing a filter: selected=%d manage=%v help=%v screen=%v",
			len(m.selectedHosts), m.manageMode, m.helpVisible, m.screen)
	}

	// Enter applies the filter; it does not start connecting.
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != ScreenHostList {
		t.Fatalf("enter left the host list while filtering: %v", m.screen)
	}
}

func TestConnectingScreenIsLeftWhenTheLeadHostFails(t *testing.T) {
	hosts := testHosts("alpha", "beta")
	m := InitialModelWithHosts(hosts, hosts, time.Second)
	step := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	step(ConnectedMsg{hostName: "beta", client: &internal.SSHClient{}})
	step(SystemInfoMsg{hostName: "beta", info: &internal.SystemInfo{}})
	if m.screen != ScreenConnecting {
		t.Fatalf("screen = %v, want still connecting while the lead host dials", m.screen)
	}

	// Nothing else was ever going to arrive: beta had already reported.
	step(ConnectedMsg{hostName: "alpha", err: errors.New("no route to host")})
	if m.screen != ScreenDashboard {
		t.Fatalf("screen = %v after the lead host failed, want the dashboard", m.screen)
	}
	if len(m.selectedHosts) != 1 || m.selectedHosts[0].Name != "beta" {
		t.Fatalf("selection = %+v, want only beta", m.selectedHosts)
	}
}

func TestDeselectingAHostKeepsTheDashboardOnAValidHost(t *testing.T) {
	hosts := testHosts("alpha", "beta")
	m := InitialModelWithHosts(hosts, hosts, time.Second)
	for _, h := range hosts {
		m.clients[h.Name] = &internal.SSHClient{}
		m.sysInfos[h.Name] = &internal.SystemInfo{}
	}
	m.width, m.height = 120, 40
	m.screen = ScreenDashboard
	m.currentHostIdx = 1 // viewing beta

	// Back to the picker, drop beta, confirm.
	m.screen = ScreenHostList
	m.selectedHosts = m.selectedHosts[:1]
	m, _ = m.beginConnect()

	if m.currentHostIdx != 0 {
		t.Fatalf("currentHostIdx = %d, want 0", m.currentHostIdx)
	}
	if _, still := m.clients["beta"]; still {
		t.Fatal("deselected host is still connected")
	}
	if got := stripANSI(m.View()); !strings.Contains(got, "alpha") || strings.Contains(got, "CONNECTING") {
		t.Fatalf("dashboard did not land on the remaining host:\n%s", got)
	}
	// The shell shortcut indexed past the end of the selection and panicked.
	next, _ := m.Update(key("s"))
	if got := next.(Model).GetSSHOnExit(); got != "alpha" {
		t.Fatalf("shell target = %q, want alpha", got)
	}
}

func TestUnreachableHostIsMarkedOfflineAndRedialed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := richModel(2, 160, 48)
	m.screen = ScreenQuad
	step := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = next.(Model)
		return cmd
	}
	original := m.clients["atlas-01"]

	step(SystemInfoMsg{hostName: "atlas-01", err: errors.New("EOF")})
	if _, offline := m.hostOffline("atlas-01"); offline {
		t.Fatal("one missed poll should not declare an outage")
	}
	step(SystemInfoMsg{hostName: "atlas-01", err: errors.New("EOF")})
	if _, offline := m.hostOffline("atlas-01"); !offline {
		t.Fatal("two missed polls should declare the host offline")
	}
	// The stale sample stays on screen, so the tile has to say what it is.
	if got := stripANSI(m.View()); !strings.Contains(got, "OFFLINE") {
		t.Fatalf("offline host is drawn as if live:\n%s", got)
	}
	if m.worstHostSeverity("atlas-01") != SevCrit {
		t.Fatal("an unreachable host should rank critical")
	}

	// The next poll redials it instead of sampling the dead connection.
	if step(TickMsg(time.Now())) == nil || !m.redialing["atlas-01"] {
		t.Fatal("poll did not redial the offline host")
	}
	// A redial that fails leaves the host in place for the next attempt.
	step(ConnectedMsg{hostName: "atlas-01", err: errors.New("connection refused")})
	if len(m.selectedHosts) != 2 || len(m.failedHosts) != 0 || m.redialing["atlas-01"] {
		t.Fatalf("failed redial dropped the host: selected=%d failed=%v redialing=%v",
			len(m.selectedHosts), m.failedHosts, m.redialing)
	}

	// One that succeeds swaps the connection in, and telemetry clears the outage.
	step(TickMsg(time.Now()))
	replacement := &internal.SSHClient{}
	step(ConnectedMsg{hostName: "atlas-01", client: replacement})
	if m.clients["atlas-01"] != replacement || m.clients["atlas-01"] == original {
		t.Fatal("redial did not replace the dead connection")
	}
	// Until the new connection has been sampled the host is still offline, and
	// further polls must not redial again: that would close the connection the
	// recovery sample is running on, and the host would never come back.
	step(TickMsg(time.Now()))
	if !m.redialing["atlas-01"] || m.clients["atlas-01"] != replacement {
		t.Fatal("a poll redialed over the connection that was about to recover the host")
	}
	// A late failure from the dead connection is not news about the new one.
	step(SystemInfoMsg{hostName: "atlas-01", client: original, err: errors.New("EOF")})
	if !m.redialing["atlas-01"] {
		t.Fatal("a stale sample from the old connection ended the redial")
	}
	step(SystemInfoMsg{hostName: "atlas-01", client: replacement, info: richInfo(0, 1)})
	if _, offline := m.hostOffline("atlas-01"); offline || m.redialing["atlas-01"] {
		t.Fatal("host still offline after reporting again")
	}
	if got := stripANSI(m.View()); strings.Contains(got, "OFFLINE") {
		t.Fatal("recovered host is still drawn offline")
	}
}

func TestConnectionsNobodyWantsAreClosedNotKept(t *testing.T) {
	hosts := testHosts("alpha", "beta")
	m := InitialModelWithHosts(hosts, hosts[:1], time.Second)
	step := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	live := &internal.SSHClient{}
	step(ConnectedMsg{hostName: "alpha", client: live})

	// beta was deselected while its dial was in flight.
	step(ConnectedMsg{hostName: "beta", client: &internal.SSHClient{}})
	if _, kept := m.clients["beta"]; kept {
		t.Fatal("a connection to a deselected host was kept open")
	}
	step(ConnectedMsg{hostName: "beta", err: errors.New("timeout")})
	if len(m.failedHosts) != 0 {
		t.Fatalf("a deselected host was reported as failed: %v", m.failedHosts)
	}
	// Its last sample, taken over the connection that was then closed, must not
	// be logged as an outage.
	step(SystemInfoMsg{hostName: "beta", err: errors.New("use of closed network connection")})
	step(SystemInfoMsg{hostName: "beta", err: errors.New("use of closed network connection")})
	if _, offline := m.hostOffline("beta"); offline {
		t.Fatal("a deselected host was declared offline")
	}

	// A second dial of a connected host must not replace the live connection.
	step(ConnectedMsg{hostName: "alpha", client: &internal.SSHClient{}})
	if m.clients["alpha"] != live {
		t.Fatal("a duplicate dial replaced the live connection")
	}
}

func TestOpeningTheFilterKeepsTheHostListOnScreen(t *testing.T) {
	names := make([]string, 60)
	for i := range names {
		names[i] = fmt.Sprintf("host-%02d", i)
	}
	m := InitialModel(testHosts(names...), time.Second)
	m.settings = DefaultSettings()
	step := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	step(tea.WindowSizeMsg{Width: 100, Height: 30})
	for _, k := range []string{"", "/", "h"} {
		if k != "" {
			step(key(k))
		}
		if rows := strings.Count(m.View(), "\n") + 1; rows > 30 {
			t.Fatalf("after %q the host list is %d rows on a 30-row terminal", k, rows)
		}
	}
}

func TestCoreEqualizerSurvivesANaNReading(t *testing.T) {
	cores := []internal.CPUCoreInfo{{Index: 0, UsagePercent: math.NaN()}, {Index: 1, UsagePercent: 50}}
	if got := renderCoreEqualizer(cores, 20); !strings.Contains(got, "\n") {
		t.Fatalf("equalizer = %q, want two rows", got)
	}
}

func TestBlankThresholdStaysDisabledAcrossRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := InitialModel(nil, time.Second)
	m.settings = DefaultSettings()
	(&m).openSettings()
	// inputs[0] is the interval; CPU's warn/crit pair follows.
	m.settingsForm.inputs[1].SetValue("")
	m.settingsForm.inputs[2].SetValue("")
	next, _ := m.saveSettingsForm()
	if got := next.(Model).settings.Thresholds.CPUPct; got != (Threshold{}) {
		t.Fatalf("live CPU threshold = %+v, want disabled", got)
	}

	loaded, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded.Thresholds.CPUPct != (Threshold{}) {
		t.Fatalf("CPU threshold came back as %+v after a restart; the alert was re-enabled", loaded.Thresholds.CPUPct)
	}
	if loaded.Thresholds.RAMPct != DefaultThresholds().RAMPct {
		t.Fatalf("untouched RAM threshold changed: %+v", loaded.Thresholds.RAMPct)
	}
}

func TestHelpShowsEveryGroupOnAnOrdinaryTerminal(t *testing.T) {
	for _, style := range StyleNames() {
		m := InitialModel(nil, time.Second)
		m.settings = DefaultSettings()
		m.settings.Style = style
		m.width, m.height = 110, 30
		m.helpVisible = true

		got := stripANSI(m.View())
		if rows := strings.Count(got, "\n") + 1; rows > 30 {
			t.Fatalf("%s: help is %d rows tall on a 30-row terminal", style, rows)
		}
		for _, group := range helpGroups() {
			last := group.entries[len(group.entries)-1]
			if !strings.Contains(got, group.title) || !strings.Contains(got, last.desc) {
				t.Fatalf("%s: help cut off the %q group:\n%s", style, group.title, got)
			}
		}
	}
}

func TestFailedHostsAreListedInAStableOrder(t *testing.T) {
	m := InitialModel(testHosts("a", "b", "c", "d"), time.Second)
	m.settings = DefaultSettings()
	m.width, m.height = 200, 30
	for _, name := range []string{"delta", "alpha", "charlie", "bravo"} {
		m.failedHosts[name] = errors.New("timeout")
	}
	first := m.View()
	if got := stripANSI(first); !strings.Contains(got, "alpha (timeout), bravo (timeout), charlie (timeout), delta (timeout)") {
		t.Fatalf("failed hosts not sorted:\n%s", got)
	}
	for range 20 {
		if m.View() != first {
			t.Fatal("the failed-host line changes between identical frames")
		}
	}
}

func TestThemeCyclingStartsFromTheThemeOnScreen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := richModel(2, 160, 48)
	m.screen = ScreenQuad
	m.settings.DefaultTheme = "nord"
	m.themePrefs = ThemePreferences{Hosts: map[string]string{}}

	// The focused tile is drawn in nord (the default), so one step forward is
	// whatever follows nord, not whatever follows the built-in default.
	m.cycleFocusedHostTheme(1)
	if got, want := m.themePrefs.Hosts["atlas-01"], nextThemeName("nord", 1); got != want {
		t.Fatalf("theme after one step from nord = %q, want %q", got, want)
	}
}

func TestViewDrawsChromeInTheDefaultThemeAndLeavesGlobalsAlone(t *testing.T) {
	withTrueColor(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	before, beforeAccent := activeStyle.Name, cyanColor

	m := richModel(1, 120, 40)
	m.helpVisible = true
	m.settings.DefaultTheme = "nord"
	nord := m.View()
	m.settings.DefaultTheme = "dracula"
	if nord == m.View() {
		t.Fatal("the help screen ignores the default theme")
	}
	if activeStyle.Name != before || cyanColor != beforeAccent {
		t.Fatalf("View leaked its style or palette: style %q -> %q", before, activeStyle.Name)
	}
}
