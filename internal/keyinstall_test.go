package internal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestEnsureLocalKeyPairGenerates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	pub, err := EnsureLocalKeyPair()
	if err != nil {
		t.Fatalf("EnsureLocalKeyPair: %v", err)
	}
	if !strings.HasPrefix(string(pub), "ssh-ed25519 ") {
		t.Fatalf("unexpected public key format: %q", string(pub))
	}

	privPath := filepath.Join(home, ".ssh", "id_ed25519")
	info, err := os.Stat(privPath)
	if err != nil {
		t.Fatalf("private key not written: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("private key perms = %o, want 600", info.Mode().Perm())
	}

	// Second call must reuse the existing key, not regenerate.
	pub2, err := EnsureLocalKeyPair()
	if err != nil {
		t.Fatalf("EnsureLocalKeyPair second call: %v", err)
	}
	if string(pub) != string(pub2) {
		t.Fatalf("key changed across calls; expected reuse")
	}
}

func TestEnsureLocalKeyPairKeepsPrivateKeyWithoutPublicFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// A private key whose .pub was never copied over, a common leftover of
	// moving keys between machines.
	privPath := filepath.Join(home, ".ssh", "id_ed25519")
	wantPub := writeTestPrivateKey(t, privPath)
	original, err := os.ReadFile(privPath)
	if err != nil {
		t.Fatal(err)
	}

	pub, err := EnsureLocalKeyPair()
	if err != nil {
		t.Fatalf("EnsureLocalKeyPair: %v", err)
	}

	after, err := os.ReadFile(privPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatalf("existing private key was overwritten")
	}
	if !bytes.Equal(pub, ssh.MarshalAuthorizedKey(wantPub)) {
		t.Fatalf("returned public key %q does not belong to the existing private key", pub)
	}
}

// runInstallScript runs the remote install snippet locally against home.
func runInstallScript(t *testing.T, home, pubKey string) {
	t.Helper()
	cmd := exec.Command("sh", "-c", buildInstallScript())
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Stdin = strings.NewReader(pubKey)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install script failed: %v: %s", err, out)
	}
}

func TestInstallScriptStartsKeyOnItsOwnLine(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	// The last entry has no trailing newline, as editors and `echo -n` leave it.
	authorizedKeys := filepath.Join(home, ".ssh", "authorized_keys")
	existing := "ssh-rsa AAAAexisting admin@laptop"
	if err := os.WriteFile(authorizedKeys, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	newKey := "ssh-ed25519 AAAAnew rigwatch"

	runInstallScript(t, home, newKey+"\n")
	runInstallScript(t, home, newKey+"\n") // installing twice must not duplicate

	data, err := os.ReadFile(authorizedKeys)
	if err != nil {
		t.Fatal(err)
	}
	if want := existing + "\n" + newKey + "\n"; string(data) != want {
		t.Fatalf("authorized_keys = %q, want %q", data, want)
	}
}

func TestBuildInstallScriptIdempotent(t *testing.T) {
	script := buildInstallScript()
	for _, want := range []string{"mkdir -p ~/.ssh", "authorized_keys", "grep -qxF", "umask 077"} {
		if !strings.Contains(script, want) {
			t.Fatalf("install script missing %q:\n%s", want, script)
		}
	}
}

func TestPasswordAuthMethods(t *testing.T) {
	methods := passwordAuthMethods("hunter2")
	if len(methods) != 2 {
		t.Fatalf("expected password + keyboard-interactive, got %d methods", len(methods))
	}
}

func TestAddKnownHostAfterUnterminatedLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}

	oldKey := newTestSigner(t).PublicKey()
	newKey := newTestSigner(t).PublicKey()

	// An existing entry without a trailing newline, e.g. after a hand edit.
	knownHostsPath := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.WriteFile(knownHostsPath, []byte(knownhosts.Line([]string{"old.example.com"}, oldKey)), 0600); err != nil {
		t.Fatal(err)
	}

	if err := AddKnownHost("new.example.com", "22", newKey); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	verify, err := knownhosts.New(knownHostsPath)
	if err != nil {
		t.Fatalf("known_hosts no longer parses: %v", err)
	}
	remote := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}
	if err := verify("old.example.com:22", remote, oldKey); err != nil {
		t.Fatalf("existing entry lost: %v", err)
	}
	if err := verify("new.example.com:22", remote, newKey); err != nil {
		t.Fatalf("new entry not usable: %v", err)
	}
}

func TestAddKnownHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}

	if err := AddKnownHost("example.com", "22", sshPub); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(home, ".ssh", "known_hosts"))
	if err != nil {
		t.Fatalf("read known_hosts: %v", err)
	}
	line := string(data)
	if !strings.Contains(line, "example.com") {
		t.Fatalf("known_hosts missing hostname: %q", line)
	}
	if !strings.Contains(line, "ssh-ed25519") {
		t.Fatalf("known_hosts missing key type: %q", line)
	}
}
