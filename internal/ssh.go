package internal

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/allisonhere/rigwatch/internal/gpu"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

var commandTimeout = 10 * time.Second

// handshakeTimeout bounds the SSH handshake (key exchange and authentication)
// once the TCP connection is up. It is deliberately generous: its job is to
// stop a silent peer from blocking forever, not to hurry a slow login.
var handshakeTimeout = 30 * time.Second

type SSHHost struct {
	Name         string
	Hostname     string
	User         string
	Port         string
	IdentityFile string
	Local        bool
	Managed      bool

	// PasswordAuth marks a host that authenticates with a password instead of a
	// key. It is persisted as `PreferredAuthentications password` in the managed
	// config so the system ssh client honors it too.
	PasswordAuth bool

	// Password is the in-memory password for a PasswordAuth host, supplied at
	// connect time. It is never serialized to disk or parsed from config.
	Password string
}

type SSHClient struct {
	client *ssh.Client
	config *SSHHost
}

func ParseSSHConfig(configPath string) ([]SSHHost, error) {
	if configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		configPath = filepath.Join(home, ".ssh", "config")
	}

	visited := make(map[string]bool)
	return parseSSHConfigRecursive(configPath, visited)
}

func EnsureLocalhost(hosts []SSHHost) []SSHHost {
	for _, host := range hosts {
		if host.Name == "localhost" {
			return hosts
		}
	}

	local := SSHHost{
		Name:     "localhost",
		Hostname: "localhost",
		User:     getValidatedUsername(),
		Local:    true,
	}
	return append([]SSHHost{local}, hosts...)
}

func parseSSHConfigRecursive(configPath string, visited map[string]bool) ([]SSHHost, error) {
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}

	if visited[absPath] {
		return nil, nil
	}
	visited[absPath] = true

	file, err := os.Open(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var hosts []SSHHost
	var currentHost *SSHHost

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, args := splitConfigLine(line)
		if len(args) == 0 {
			continue
		}
		value := strings.Join(args, " ")

		if key == "include" {
			for _, includePath := range args {
				if strings.HasPrefix(includePath, "~/") || filepath.IsAbs(includePath) {
					includePath = expandPath(includePath)
				}

				if !filepath.IsAbs(includePath) {
					configDir := filepath.Dir(configPath)
					includePath = filepath.Join(configDir, includePath)
				}

				matches, err := filepath.Glob(includePath)
				if err != nil {
					continue
				}

				for _, match := range matches {
					includedHosts, err := parseSSHConfigRecursive(match, visited)
					if err != nil {
						continue
					}
					hosts = append(hosts, includedHosts...)
				}
			}
			continue
		}

		if key == "match" {
			// A Match block ends the Host block before it; its directives are
			// conditional and do not belong to that host.
			if currentHost != nil {
				hosts = append(hosts, concreteHosts(*currentHost)...)
				currentHost = nil
			}
			continue
		}

		if key == "host" {
			if currentHost != nil {
				hosts = append(hosts, concreteHosts(*currentHost)...)
			}

			currentHost = &SSHHost{
				Name: value,
				Port: "22",
			}
		} else if currentHost != nil {
			switch key {
			case "hostname":
				currentHost.Hostname = value
			case "user":
				currentHost.User = value
			case "port":
				currentHost.Port = value
			case "identityfile":
				currentHost.IdentityFile = expandPath(value)
			case "preferredauthentications":
				currentHost.PasswordAuth = strings.Contains(strings.ToLower(value), "password")
			}
		}
	}

	if currentHost != nil {
		hosts = append(hosts, concreteHosts(*currentHost)...)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return hosts, nil
}

// splitConfigLine breaks an ssh_config line into its lowercased keyword and its
// arguments the way OpenSSH does: the keyword may be followed by "=" instead of
// whitespace, arguments may be double-quoted, and an unquoted "#" starts a
// trailing comment.
func splitConfigLine(line string) (string, []string) {
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	key := strings.ToLower(line[:end])

	rest := strings.TrimLeft(line[end:], " \t")
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimLeft(rest[1:], " \t")
	}

	var args []string
	for rest != "" && rest[0] != '#' {
		var arg string
		if rest[0] == '"' {
			arg, rest, _ = strings.Cut(rest[1:], `"`)
		} else if end := strings.IndexAny(rest, " \t"); end >= 0 {
			arg, rest = rest[:end], rest[end:]
		} else {
			arg, rest = rest, ""
		}
		args = append(args, arg)
		rest = strings.TrimLeft(rest, " \t")
	}
	return key, args
}

func concreteHosts(host SSHHost) []SSHHost {
	patterns := strings.Fields(host.Name)
	if len(patterns) == 0 {
		return nil
	}

	hosts := make([]SSHHost, 0, len(patterns))
	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") || strings.Contains(pattern, "*") || strings.Contains(pattern, "?") {
			continue
		}

		h := host
		h.Name = pattern
		hosts = append(hosts, h)
	}

	return hosts
}

func expandPath(path string) string {
	if path == "" {
		return ""
	}

	path = filepath.Clean(path)

	if strings.Contains(path, "..") {
		return ""
	}

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		expandedPath := filepath.Join(home, path[2:])

		absHome, err := filepath.Abs(home)
		if err != nil {
			return ""
		}
		absPath, err := filepath.Abs(expandedPath)
		if err != nil {
			return ""
		}

		if !strings.HasPrefix(absPath, absHome) {
			return ""
		}

		return expandedPath
	}

	if filepath.IsAbs(path) {
		home, _ := os.UserHomeDir()
		sshDir := filepath.Join(home, ".ssh")

		absPath, err := filepath.Abs(path)
		if err != nil {
			return ""
		}

		// Anything under the home directory is already accepted in its "~/"
		// form, and the managed config writes those paths back out absolute.
		// Trimmed first: a home of "/" would otherwise make the prefix "//".
		separator := string(filepath.Separator)
		underHome := home != "" && strings.HasPrefix(absPath, strings.TrimSuffix(filepath.Clean(home), separator)+separator)
		if underHome || strings.HasPrefix(absPath, sshDir) || strings.HasPrefix(absPath, "/etc/ssh") {
			return path
		}

		return ""
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh", path)
}

// getHostKeyCallback returns the known_hosts verifier together with the host key
// algorithms known_hosts already holds for addr (nil when it holds none).
func getHostKeyCallback(addr string) (ssh.HostKeyCallback, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, fmt.Errorf("unable to get user home directory: %w", err)
	}

	knownHostsPath := filepath.Join(home, ".ssh", "known_hosts")

	if _, err := os.Stat(knownHostsPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(knownHostsPath), 0700); err != nil {
			return nil, nil, fmt.Errorf("unable to create .ssh directory: %w", err)
		}
		if _, err := os.Create(knownHostsPath); err != nil {
			return nil, nil, fmt.Errorf("unable to create known_hosts file: %w", err)
		}
	}

	hostKeyCallback, err := knownhosts.New(knownHostsPath)
	if err != nil {
		return nil, nil, fmt.Errorf("unable to load known_hosts: %w", err)
	}

	return ssh.HostKeyCallback(func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := hostKeyCallback(hostname, remote, key)
		if err != nil {
			if keyErr, ok := err.(*knownhosts.KeyError); ok && len(keyErr.Want) > 0 {
				return fmt.Errorf("host key verification failed: host key has changed for %s. Remove the old key from %s if you trust this connection", hostname, knownHostsPath)
			} else if keyErr, ok := err.(*knownhosts.KeyError); ok && len(keyErr.Want) == 0 {
				return fmt.Errorf("host key verification failed: %s is not in known_hosts. Add the host key to %s or run 'ssh %s' first to accept the host key", hostname, knownHostsPath, hostname)
			}
			return fmt.Errorf("host key verification failed: %w", err)
		}
		return nil
	}), knownHostKeyAlgorithms(hostKeyCallback, knownHostsPath, addr), nil
}

// probeKey matches no known_hosts entry, so verifying it makes knownhosts list
// every key it holds for a host.
type probeKey struct{}

func (probeKey) Type() string                        { return "rigwatch-probe" }
func (probeKey) Marshal() []byte                     { return []byte("rigwatch-probe") }
func (probeKey) Verify([]byte, *ssh.Signature) error { return errors.New("probe key") }

// knownHostKeyAlgorithms returns the host key algorithms to request from addr so
// the server presents a key type known_hosts can verify. Left to its defaults
// the client may negotiate, say, ECDSA with a host whose only recorded key is
// Ed25519, and the mismatch is then reported as a changed host key.
func knownHostKeyAlgorithms(verify ssh.HostKeyCallback, knownHostsPath, addr string) []string {
	var keyErr *knownhosts.KeyError
	if !errors.As(verify(addr, &net.TCPAddr{}, probeKey{}), &keyErr) {
		return nil
	}

	data, _ := os.ReadFile(knownHostsPath)
	lines := strings.Split(string(data), "\n")

	var algorithms []string
	add := func(algorithm string) {
		if !slices.Contains(algorithms, algorithm) {
			algorithms = append(algorithms, algorithm)
		}
	}
	for _, known := range keyErr.Want {
		// A certificate authority vouches for host certificates of any key
		// type, so its own key type says nothing about what to request.
		if known.Line >= 1 && known.Line <= len(lines) &&
			strings.HasPrefix(strings.TrimSpace(lines[known.Line-1]), "@cert-authority") {
			return nil
		}
		keyType := known.Key.Type()
		if keyType == ssh.KeyAlgoRSA {
			add(ssh.KeyAlgoRSASHA512)
			add(ssh.KeyAlgoRSASHA256)
		}
		add(keyType)
	}
	return algorithms
}

// dialSSH is ssh.Dial with a deadline on the SSH handshake as well. ssh.Dial
// only bounds the TCP connect, so a peer that accepts the connection and then
// stays silent would block the caller forever.
func dialSSH(addr string, config *ssh.ClientConfig) (*ssh.Client, error) {
	conn, err := net.DialTimeout("tcp", addr, config.Timeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	clientConn, chans, reqs, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(clientConn, chans, reqs), nil
}

func getValidatedUsername() string {
	user := os.Getenv("USER")
	if user == "" {
		// USER is not set in containers or under most service managers.
		if current, err := osuser.Current(); err == nil {
			user = current.Username
		}
	}
	if user == "" {
		return ""
	}

	if len(user) > 32 {
		return ""
	}

	for _, char := range user {
		isAllowed := (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '_' || char == '-' || char == '.'
		if !isAllowed {
			return ""
		}
	}

	return user
}

func getValidatedSSHAuthSock() string {
	socket := os.Getenv("SSH_AUTH_SOCK")
	if socket == "" {
		return ""
	}

	if !filepath.IsAbs(socket) {
		return ""
	}

	cleanSocket := filepath.Clean(socket)
	if strings.Contains(cleanSocket, "..") {
		return ""
	}

	validPrefixes := []string{
		"/tmp/",
		"/var/run/",
		"/run/",
	}

	if tmpDir := os.Getenv("TMPDIR"); tmpDir != "" {
		validPrefixes = append(validPrefixes, tmpDir)
	}

	for _, prefix := range validPrefixes {
		if strings.HasPrefix(cleanSocket, prefix) {
			return socket
		}
	}

	if info, err := os.Stat(socket); err == nil {
		if info.Mode()&os.ModeSocket != 0 {
			return socket
		}
	}

	return ""
}

func NewSSHClient(host SSHHost) (*SSHClient, error) {
	if host.Local {
		if host.Hostname == "" {
			host.Hostname = "localhost"
		}
		if host.User == "" {
			host.User = getValidatedUsername()
		}
		return &SSHClient{config: &host}, nil
	}

	if host.Hostname == "" {
		host.Hostname = host.Name
	}
	if host.User == "" {
		host.User = getValidatedUsername()
	}
	if host.Port == "" {
		host.Port = "22"
	}
	// Hosts built outside the config parser (the connection manager form) carry
	// the identity file as typed, e.g. "~/.ssh/id_work".
	host.IdentityFile = expandPath(host.IdentityFile)

	var authMethods []ssh.AuthMethod

	// Password auth: when a password was supplied for this host it takes priority,
	// so a password-auth host doesn't stall trying keys the server will reject.
	if host.Password != "" {
		authMethods = append(authMethods, passwordAuth(host.Password)...)
	}

	// The client only ever uses the first AuthMethod of each kind, so every key
	// source has to be offered through a single public key method.
	var identityKeys, defaultKeys []ssh.Signer

	// First, try the specific identity file from SSH config (highest priority)
	if host.IdentityFile != "" {
		if signer, err := publicKeySigner(host.IdentityFile); err == nil {
			identityKeys = append(identityKeys, signer)
		}
	}

	// Second, try SSH agent (if available)
	agentClient, agentConn, agentErr := sshAgentClient()
	if agentErr == nil {
		// The agent is only consulted while authenticating.
		defer func() { _ = agentConn.Close() }()
	}

	// Finally, try default key files as fallback
	home, err := os.UserHomeDir()
	if err == nil {
		defaultKeyPaths := []string{
			filepath.Join(home, ".ssh", "id_rsa"),
			filepath.Join(home, ".ssh", "id_ed25519"),
			filepath.Join(home, ".ssh", "id_ecdsa"),
		}
		for _, keyPath := range defaultKeyPaths {
			// Skip if this is the same as the identity file we already tried
			if keyPath != host.IdentityFile {
				if signer, err := publicKeySigner(keyPath); err == nil {
					defaultKeys = append(defaultKeys, signer)
				}
			}
		}
	}

	if len(identityKeys) > 0 || agentErr == nil || len(defaultKeys) > 0 {
		authMethods = append(authMethods, ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			signers := slices.Clone(identityKeys)
			if agentErr == nil {
				if agentKeys, err := agentClient.Signers(); err == nil {
					signers = append(signers, agentKeys...)
				}
			}
			return append(signers, defaultKeys...), nil
		}))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no authentication methods available")
	}

	addr := net.JoinHostPort(host.Hostname, host.Port)
	hostKeyCallback, hostKeyAlgorithms, err := getHostKeyCallback(addr)
	if err != nil {
		return nil, fmt.Errorf("failed to setup host key verification: %w", err)
	}

	config := &ssh.ClientConfig{
		User:              host.User,
		Auth:              authMethods,
		HostKeyCallback:   hostKeyCallback,
		HostKeyAlgorithms: hostKeyAlgorithms,
		Timeout:           10 * time.Second,
	}

	client, err := dialSSH(addr, config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	return &SSHClient{
		client: client,
		config: &host,
	}, nil
}

// passwordAuth returns the password-based auth methods for a host: the plain
// password method plus a keyboard-interactive responder that answers every
// prompt with the same password (covering servers that only offer the latter).
func passwordAuth(password string) []ssh.AuthMethod {
	ki := ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range answers {
			answers[i] = password
		}
		return answers, nil
	})
	return []ssh.AuthMethod{ssh.Password(password), ki}
}

func publicKeySigner(keyPath string) (ssh.Signer, error) {
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}

	// if it's an encrypted key error, we can't handle it without a passphrase
	// just return the error - SSH agent should handle these keys
	return ssh.ParsePrivateKey(key)
}

// sshAgentClient connects to the SSH agent. The caller owns the returned
// connection and must close it.
func sshAgentClient() (agent.ExtendedAgent, net.Conn, error) {
	socket := getValidatedSSHAuthSock()
	if socket == "" {
		return nil, nil, fmt.Errorf("SSH_AUTH_SOCK not set or invalid")
	}

	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to SSH agent: %w", err)
	}

	return agent.NewClient(conn), conn, nil
}

func isAllowedCommand(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	allowedExact := []string{
		"cat /proc/net/dev",
		"cat /proc/loadavg",
		"cat /proc/diskstats",
		"cat /proc/uptime",
		"grep -H . /sys/class/thermal/thermal_zone*/type /sys/class/thermal/thermal_zone*/temp",
		"grep -H . /sys/class/hwmon/hwmon*/temp*_label /sys/class/hwmon/hwmon*/temp*_input 2>/dev/null || true",
		"find -L /sys/class/hwmon -maxdepth 2 \\( -name 'temp*_input' -o -name 'temp*_label' \\) -exec grep -H . {} + 2>/dev/null || true",
		"find -L /sys/class/hwmon -maxdepth 2 \\( -name 'fan*_input' -o -name 'fan*_label' \\) -exec grep -H . {} + 2>/dev/null || true",
		"ps -eo pid=,comm=,pcpu=,pmem= --sort=-pcpu | head -n 25",
		gpu.DRMProbeCommand,
		gpu.DRMProcessCommand,
		gpu.PCIProbeCommand,
		cpuFreqCommand,
	}
	for _, allowed := range allowedExact {
		if cmd == allowed {
			return true
		}
	}

	allowedPrefixes := []string{
		"lscpu ",
		"env LC_ALL=C lscpu ",
		"top -",
		"env LC_ALL=C top -",
		"which ",
		"nvidia-smi ",
		"amd-smi ",
		"rocm-smi ",
		"free -",
		"env LC_ALL=C free -",
		"df -",
		"lspci ",
	}

	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(cmd, prefix) {
			return true
		}
	}

	return false
}

func (c *SSHClient) ExecuteCommand(cmd string) (string, error) {
	if !isAllowedCommand(cmd) {
		return "", fmt.Errorf("command not in allowed list: %s", cmd)
	}

	if c.config != nil && c.config.Local {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cancel()

		// Callers parse the output as data, so stderr (shell locale warnings
		// and the like) is only returned alongside a failure.
		var stdout, stderr bytes.Buffer
		localCmd := exec.CommandContext(ctx, "sh", "-c", cmd)
		localCmd.Stdout, localCmd.Stderr = &stdout, &stderr
		err := localCmd.Run()
		if ctx.Err() == context.DeadlineExceeded {
			return stdout.String() + stderr.String(), fmt.Errorf("command timed out after %s: %s", commandTimeout, cmd)
		}
		if err != nil {
			return stdout.String() + stderr.String(), err
		}
		return stdout.String(), nil
	}

	timer := time.NewTimer(commandTimeout)
	defer timer.Stop()

	// Opening the session waits on the remote too, so it shares the command's
	// deadline: a peer that vanished without closing the connection would
	// otherwise block here until TCP gives up.
	type sessionResult struct {
		session *ssh.Session
		err     error
	}
	opened := make(chan sessionResult, 1)
	go func() {
		session, err := c.client.NewSession()
		opened <- sessionResult{session: session, err: err}
	}()

	var session *ssh.Session
	select {
	case result := <-opened:
		if result.err != nil {
			return "", result.err
		}
		session = result.session
	case <-timer.C:
		go func() {
			if result := <-opened; result.session != nil {
				_ = result.session.Close()
			}
		}()
		return "", fmt.Errorf("command timed out after %s: %s", commandTimeout, cmd)
	}
	defer func() { _ = session.Close() }()

	var stdout, stderr bytes.Buffer
	session.Stdout, session.Stderr = &stdout, &stderr
	done := make(chan error, 1)
	go func() { done <- session.Run(cmd) }()

	select {
	case err := <-done:
		if err != nil {
			return stdout.String() + stderr.String(), err
		}
		return stdout.String(), nil
	case <-timer.C:
		_ = session.Close()
		return "", fmt.Errorf("command timed out after %s: %s", commandTimeout, cmd)
	}
}

func (c *SSHClient) Close() error {
	if c.client != nil {
		return c.client.Close()
	}
	return nil
}
