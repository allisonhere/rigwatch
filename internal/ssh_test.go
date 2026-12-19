package internal

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	osuser "os/user"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func writeSSHConfigFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}
	return path
}

func TestParseSSHConfigParsesHostBlocks(t *testing.T) {
	dir := t.TempDir()
	configPath := writeSSHConfigFixture(t, dir, "config", `
Host web
    HostName web.example.com
    User deploy
    Port 2222
    IdentityFile id_ed25519

Host *
    User ignored
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	want := []SSHHost{{
		Name:         "web",
		Hostname:     "web.example.com",
		User:         "deploy",
		Port:         "2222",
		IdentityFile: filepath.Join(os.Getenv("HOME"), ".ssh", "id_ed25519"),
	}}
	if !reflect.DeepEqual(hosts, want) {
		t.Fatalf("hosts = %#v, want %#v", hosts, want)
	}
}

func TestParseSSHConfigIncludesRelativeGlobs(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "conf.d"), 0700); err != nil {
		t.Fatalf("mkdir conf.d: %v", err)
	}
	writeSSHConfigFixture(t, filepath.Join(dir, "conf.d"), "a.conf", `
Host included
    HostName included.example.com
`)
	configPath := writeSSHConfigFixture(t, dir, "config", `
Include conf.d/*.conf
Host main
    HostName main.example.com
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	gotNames := make([]string, len(hosts))
	for i, host := range hosts {
		gotNames[i] = host.Name
	}
	wantNames := []string{"included", "main"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("host names = %#v, want %#v", gotNames, wantNames)
	}
}

func TestParseSSHConfigSplitsMultipleConcreteHostPatterns(t *testing.T) {
	dir := t.TempDir()
	configPath := writeSSHConfigFixture(t, dir, "config", `
Host app db *.internal ?astion
    HostName shared.example.com
    User deploy
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	gotNames := make([]string, len(hosts))
	for i, host := range hosts {
		gotNames[i] = host.Name
	}
	wantNames := []string{"app", "db"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("host names = %#v, want %#v", gotNames, wantNames)
	}
}

func TestParseSSHConfigEqualsQuotesAndTrailingComments(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	configPath := writeSSHConfigFixture(t, dir, "config", `
Host web # production box
    HostName=web.example.com
    Port = 2222 # non-standard
    User "deploy"
    IdentityFile "~/.ssh/my key"
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	want := []SSHHost{{
		Name:         "web",
		Hostname:     "web.example.com",
		User:         "deploy",
		Port:         "2222",
		IdentityFile: filepath.Join(os.Getenv("HOME"), ".ssh", "my key"),
	}}
	if !reflect.DeepEqual(hosts, want) {
		t.Fatalf("hosts = %#v, want %#v", hosts, want)
	}
}

func TestParseSSHConfigIncludeWithSeveralPaths(t *testing.T) {
	dir := t.TempDir()
	writeSSHConfigFixture(t, dir, "work.conf", "Host work\n    HostName work.example.com\n")
	writeSSHConfigFixture(t, dir, "home.conf", "Host home\n    HostName home.example.com\n")
	configPath := writeSSHConfigFixture(t, dir, "config", "Include work.conf home.conf\n")

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	gotNames := make([]string, len(hosts))
	for i, host := range hosts {
		gotNames[i] = host.Name
	}
	wantNames := []string{"work", "home"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("host names = %#v, want %#v", gotNames, wantNames)
	}
}

func TestParseSSHConfigMatchBlockDoesNotLeakIntoHost(t *testing.T) {
	dir := t.TempDir()
	configPath := writeSSHConfigFixture(t, dir, "config", `
Host web
    HostName web.example.com
    User deploy

Match host *.corp.example.com
    User corp
    Port 2222
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}

	want := []SSHHost{{Name: "web", Hostname: "web.example.com", User: "deploy", Port: "22"}}
	if !reflect.DeepEqual(hosts, want) {
		t.Fatalf("hosts = %#v, want %#v", hosts, want)
	}
}

func TestParseSSHConfigSkipsNegatedHostPatterns(t *testing.T) {
	dir := t.TempDir()
	configPath := writeSSHConfigFixture(t, dir, "config", `
Host app *.example.com !gateway.example.com
    User deploy
`)

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}
	if len(hosts) != 1 || hosts[0].Name != "app" {
		t.Fatalf("hosts = %#v, want only app", hosts)
	}
}

func TestParseSSHConfigRecursiveIncludeGuard(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	if err := os.WriteFile(configPath, []byte(`
Include config
Host loop-safe
    HostName loop.example.com
`), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatalf("ParseSSHConfig returned error: %v", err)
	}
	if len(hosts) != 1 || hosts[0].Name != "loop-safe" {
		t.Fatalf("hosts = %#v, want one loop-safe host", hosts)
	}
}

func TestParseSSHConfigMissingFileReturnsEmptyHosts(t *testing.T) {
	hosts, err := ParseSSHConfig(filepath.Join(t.TempDir(), "missing-config"))
	if err != nil {
		t.Fatalf("ParseSSHConfig missing file error = %v, want nil", err)
	}
	if len(hosts) != 0 {
		t.Fatalf("hosts = %#v, want empty", hosts)
	}
}

func TestEnsureLocalhostPrependsSelectableLocalhost(t *testing.T) {
	hosts := EnsureLocalhost([]SSHHost{{Name: "remote", Hostname: "remote.example.com", Port: "22"}})
	if len(hosts) != 2 {
		t.Fatalf("hosts len = %d, want 2: %#v", len(hosts), hosts)
	}
	if hosts[0].Name != "localhost" || !hosts[0].Local {
		t.Fatalf("first host = %#v, want synthetic local localhost", hosts[0])
	}
	if hosts[1].Name != "remote" {
		t.Fatalf("second host = %#v, want original remote", hosts[1])
	}
}

func TestEnsureLocalhostDoesNotDuplicateConfiguredLocalhost(t *testing.T) {
	configured := SSHHost{Name: "localhost", Hostname: "127.0.0.1", Port: "2222"}
	hosts := EnsureLocalhost([]SSHHost{configured})
	if !reflect.DeepEqual(hosts, []SSHHost{configured}) {
		t.Fatalf("hosts = %#v, want configured localhost unchanged", hosts)
	}
}

func TestLocalhostClientExecutesAllowedCommandWithoutSSH(t *testing.T) {
	client, err := NewSSHClient(SSHHost{Name: "localhost", Hostname: "localhost", Local: true})
	if err != nil {
		t.Fatalf("NewSSHClient(localhost) returned error: %v", err)
	}
	if client.client != nil {
		t.Fatalf("local client should not create an ssh connection")
	}

	output, err := client.ExecuteCommand("which sh")
	if err != nil {
		t.Fatalf("ExecuteCommand(which sh) returned error: %v", err)
	}
	if !strings.Contains(output, "sh") {
		t.Fatalf("output = %q, want path containing sh", output)
	}
}

func TestLocalhostCommandOutputExcludesStderr(t *testing.T) {
	client, err := NewSSHClient(SSHHost{Name: "localhost", Hostname: "localhost", Local: true})
	if err != nil {
		t.Fatalf("NewSSHClient(localhost) returned error: %v", err)
	}

	// A shell with a broken locale prints a warning to stderr on every command;
	// the parsers must only ever see the command's own output.
	output, err := client.ExecuteCommand("which sh; echo setlocale-warning >&2")
	if err != nil {
		t.Fatalf("ExecuteCommand returned error: %v", err)
	}
	if strings.Contains(output, "setlocale-warning") {
		t.Fatalf("output = %q, want stdout only", output)
	}
	if !strings.Contains(output, "sh") {
		t.Fatalf("output = %q, want path containing sh", output)
	}
}

func TestValidatedUsernameWithoutUSEREnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("account names are not validated usernames on Windows")
	}
	current, err := osuser.Current()
	if err != nil {
		t.Skipf("cannot look up current user: %v", err)
	}

	// Containers and service managers start processes without USER.
	t.Setenv("USER", "")
	if got := getValidatedUsername(); got != current.Username {
		t.Fatalf("getValidatedUsername() = %q, want %q", got, current.Username)
	}
}

// isolateSSHHome points HOME at an empty directory with a ~/.ssh and disables
// the agent, so a test controls every key and known_hosts entry in play.
func isolateSSHHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatalf("mkdir .ssh: %v", err)
	}
	return home
}

func newTestSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer
}

// writeTestPrivateKey writes a new unencrypted private key to path and returns
// its public half.
func writeTestPrivateKey(t *testing.T, path string) ssh.PublicKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("public key: %v", err)
	}
	return sshPub
}

// startTestSSHServer runs an in-process SSH server on a loopback listener and
// returns its host and port. serve handles each authenticated connection; nil
// rejects every channel.
func startTestSSHServer(t *testing.T, config *ssh.ServerConfig, serve func(*ssh.ServerConn, <-chan ssh.NewChannel)) (string, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				serverConn, chans, reqs, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				if serve != nil {
					serve(serverConn, chans)
					return
				}
				for newChannel := range chans {
					_ = newChannel.Reject(ssh.Prohibited, "no channels")
				}
			}()
		}
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	return host, port
}

// acceptOnlyKey builds a server config that authenticates exactly one public key.
func acceptOnlyKey(hostKey ssh.Signer, accepted ssh.PublicKey) *ssh.ServerConfig {
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), accepted.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	config.AddHostKey(hostKey)
	return config
}

// acceptPassword builds a server config that authenticates one password.
func acceptPassword(password string, hostKeys ...ssh.Signer) *ssh.ServerConfig {
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, got []byte) (*ssh.Permissions, error) {
			if string(got) == password {
				return nil, nil
			}
			return nil, errors.New("wrong password")
		},
	}
	for _, hostKey := range hostKeys {
		config.AddHostKey(hostKey)
	}
	return config
}

// closedLoopbackPort returns a loopback port nothing is listening on.
func closedLoopbackPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	_ = listener.Close()
	return port
}

func TestNewSSHClientTriesDefaultKeyAfterRejectedIdentityFile(t *testing.T) {
	home := isolateSSHHome(t)
	identityPath := filepath.Join(home, ".ssh", "id_work")
	writeTestPrivateKey(t, identityPath)
	accepted := writeTestPrivateKey(t, filepath.Join(home, ".ssh", "id_ed25519"))

	hostKey := newTestSigner(t)
	host, port := startTestSSHServer(t, acceptOnlyKey(hostKey, accepted), nil)
	if err := AddKnownHost(host, port, hostKey.PublicKey()); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	// The server rejects the configured identity file; the default key must
	// still be offered, exactly as ssh itself would.
	client, err := NewSSHClient(SSHHost{Name: "box", Hostname: host, Port: port, User: "deploy", IdentityFile: identityPath})
	if err != nil {
		t.Fatalf("NewSSHClient: %v", err)
	}
	_ = client.Close()
}

func TestNewSSHClientExpandsTildeIdentityFile(t *testing.T) {
	home := isolateSSHHome(t)
	accepted := writeTestPrivateKey(t, filepath.Join(home, "keys", "id_work"))

	hostKey := newTestSigner(t)
	host, port := startTestSSHServer(t, acceptOnlyKey(hostKey, accepted), nil)
	if err := AddKnownHost(host, port, hostKey.PublicKey()); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	// The connection manager hands over the identity file exactly as typed.
	client, err := NewSSHClient(SSHHost{Name: "box", Hostname: host, Port: port, User: "deploy", IdentityFile: "~/keys/id_work"})
	if err != nil {
		t.Fatalf("NewSSHClient: %v", err)
	}
	_ = client.Close()
}

func TestNewSSHClientRequestsHostKeyTypeFromKnownHosts(t *testing.T) {
	isolateSSHHome(t)

	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	ecdsaHostKey, err := ssh.NewSignerFromKey(ecdsaKey)
	if err != nil {
		t.Fatalf("ecdsa signer: %v", err)
	}
	ed25519HostKey := newTestSigner(t)

	// The server offers both key types, as a stock sshd does, but known_hosts
	// only records the Ed25519 one, which is what `ssh` stores on first contact.
	host, port := startTestSSHServer(t, acceptPassword("hunter2", ecdsaHostKey, ed25519HostKey), nil)
	if err := AddKnownHost(host, port, ed25519HostKey.PublicKey()); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	client, err := NewSSHClient(SSHHost{Name: "box", Hostname: host, Port: port, User: "deploy", Password: "hunter2"})
	if err != nil {
		t.Fatalf("NewSSHClient: %v", err)
	}
	_ = client.Close()
}

func TestScanHostKeyCapturesTheKeyConnectionsWillNegotiate(t *testing.T) {
	isolateSSHHome(t)

	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	ecdsaHostKey, err := ssh.NewSignerFromKey(ecdsaKey)
	if err != nil {
		t.Fatalf("ecdsa signer: %v", err)
	}
	staleKey, currentKey := newTestSigner(t), newTestSigner(t)

	// The host was rekeyed: known_hosts still holds its old Ed25519 key.
	host, port := startTestSSHServer(t, acceptPassword("hunter2", ecdsaHostKey, currentKey), nil)
	if err := AddKnownHost(host, port, staleKey.PublicKey()); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}
	target := SSHHost{Name: "box", Hostname: host, Port: port, User: "deploy", Password: "hunter2"}
	if _, err := NewSSHClient(target); err == nil {
		t.Fatal("expected the stale key to be rejected")
	}

	// Trusting the scanned key must make the host reachable. Scanning with the
	// default algorithm order captured the ECDSA key, which later connections
	// (restricted to the types known_hosts lists, Ed25519 first) never saw.
	scanned, _, err := ScanHostKey(target)
	if err != nil {
		t.Fatalf("ScanHostKey: %v", err)
	}
	if err := AddKnownHost(host, port, scanned); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}
	client, err := NewSSHClient(target)
	if err != nil {
		t.Fatalf("host still unreachable after trusting the scanned key: %v", err)
	}
	_ = client.Close()
}

func TestExpandPathAcceptsAbsolutePathWhenHomeIsRoot(t *testing.T) {
	// Containers running as an arbitrary UID often have HOME=/, where a parsed
	// "~/keys/id" is already "/keys/id" by the time it is expanded again.
	t.Setenv("HOME", "/")
	if got := expandPath("/keys/id"); got != "/keys/id" {
		t.Fatalf("expandPath(/keys/id) with HOME=/ = %q, want the path unchanged", got)
	}
}

func TestNewSSHClientBracketsIPv6Address(t *testing.T) {
	isolateSSHHome(t)
	port := closedLoopbackPort(t)

	_, err := NewSSHClient(SSHHost{Name: "v6", Hostname: "::1", Port: port, User: "deploy", Password: "hunter2"})
	if err == nil {
		t.Fatalf("expected a connection error on a closed port")
	}
	if !strings.Contains(err.Error(), "[::1]:"+port) {
		t.Fatalf("error = %v, want a dial of [::1]:%s", err, port)
	}
}

func TestNewSSHClientClosesAgentConnection(t *testing.T) {
	isolateSSHHome(t)

	socket := filepath.Join(t.TempDir(), "agent.sock")
	agentListener, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	t.Cleanup(func() { _ = agentListener.Close() })
	t.Setenv("SSH_AUTH_SOCK", socket)

	accepted := make(chan net.Conn, 1)
	go func() {
		if conn, err := agentListener.Accept(); err == nil {
			accepted <- conn
		}
	}()

	if _, err := NewSSHClient(SSHHost{Name: "down", Hostname: "127.0.0.1", Port: closedLoopbackPort(t), User: "deploy"}); err == nil {
		t.Fatalf("expected a connection error on a closed port")
	}

	select {
	case conn := <-accepted:
		defer func() { _ = conn.Close() }()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
			t.Fatalf("agent connection left open after NewSSHClient returned (read error = %v)", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("agent was never contacted")
	}
}

func TestNewSSHClientTimesOutOnSilentPeer(t *testing.T) {
	isolateSSHHome(t)
	previous := handshakeTimeout
	handshakeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { handshakeTimeout = previous })

	// A peer that accepts the TCP connection but never speaks SSH.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	held := make(chan net.Conn, 1)
	go func() {
		if conn, err := listener.Accept(); err == nil {
			held <- conn // kept open and silent
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		select {
		case conn := <-held:
			_ = conn.Close()
		default:
		}
	})
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := NewSSHClient(SSHHost{Name: "hung", Hostname: host, Port: port, User: "deploy", Password: "hunter2"})
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("expected a handshake timeout")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("NewSSHClient still blocked on a peer that never completes the handshake")
	}
}

func TestExecuteCommandTimesOutOpeningSession(t *testing.T) {
	isolateSSHHome(t)

	// The server authenticates and then goes quiet, like a host that lost power
	// without closing the connection: channel requests are never answered.
	hostKey := newTestSigner(t)
	host, port := startTestSSHServer(t, acceptPassword("hunter2", hostKey), func(conn *ssh.ServerConn, _ <-chan ssh.NewChannel) {
		_ = conn.Wait()
	})
	if err := AddKnownHost(host, port, hostKey.PublicKey()); err != nil {
		t.Fatalf("AddKnownHost: %v", err)
	}

	client, err := NewSSHClient(SSHHost{Name: "box", Hostname: host, Port: port, User: "deploy", Password: "hunter2"})
	if err != nil {
		t.Fatalf("NewSSHClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	previous := commandTimeout
	commandTimeout = 200 * time.Millisecond
	t.Cleanup(func() { commandTimeout = previous })

	done := make(chan error, 1)
	go func() {
		_, err := client.ExecuteCommand("cat /proc/uptime")
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "timed out after") {
			t.Fatalf("error = %v, want a command timeout", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("ExecuteCommand still blocked opening a session on an unresponsive host")
	}
}

func TestLocalhostCommandTimeout(t *testing.T) {
	previous := commandTimeout
	commandTimeout = 0
	t.Cleanup(func() { commandTimeout = previous })

	client, err := NewSSHClient(SSHHost{Name: "localhost", Hostname: "localhost", Local: true})
	if err != nil {
		t.Fatalf("NewSSHClient(localhost) returned error: %v", err)
	}

	_, err = client.ExecuteCommand("which sh")
	if err == nil {
		t.Fatalf("expected command timeout")
	}
	if !strings.Contains(err.Error(), "timed out after") {
		t.Fatalf("timeout error = %v", err)
	}
}
