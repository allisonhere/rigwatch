package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadDeleteRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	host := SSHHost{Name: "box", Hostname: "10.0.0.5", User: "ubuntu", Port: "2222"}
	if err := SaveManagedHost(host); err != nil {
		t.Fatalf("SaveManagedHost: %v", err)
	}

	hosts, err := LoadManagedHosts()
	if err != nil {
		t.Fatalf("LoadManagedHosts: %v", err)
	}
	if len(hosts) != 1 {
		t.Fatalf("expected 1 managed host, got %d", len(hosts))
	}
	got := hosts[0]
	if got.Name != "box" || got.Hostname != "10.0.0.5" || got.User != "ubuntu" || got.Port != "2222" {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
	if !got.Managed {
		t.Fatalf("expected Managed=true")
	}

	// Updating the same name should replace, not duplicate.
	host.User = "root"
	if err := SaveManagedHost(host); err != nil {
		t.Fatalf("SaveManagedHost update: %v", err)
	}
	hosts, _ = LoadManagedHosts()
	if len(hosts) != 1 {
		t.Fatalf("expected 1 host after update, got %d", len(hosts))
	}
	if hosts[0].User != "root" {
		t.Fatalf("expected updated user root, got %q", hosts[0].User)
	}

	if err := DeleteManagedHost("box"); err != nil {
		t.Fatalf("DeleteManagedHost: %v", err)
	}
	hosts, _ = LoadManagedHosts()
	if len(hosts) != 0 {
		t.Fatalf("expected 0 hosts after delete, got %d", len(hosts))
	}
}

func TestEnsureIncludeDirectiveIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	for i := 0; i < 3; i++ {
		if err := EnsureIncludeDirective(); err != nil {
			t.Fatalf("EnsureIncludeDirective: %v", err)
		}
	}

	configPath := filepath.Join(home, ".ssh", "config")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if n := strings.Count(string(data), "Include "+managedConfigName); n != 1 {
		t.Fatalf("expected exactly 1 Include directive, got %d", n)
	}

	managedPath := filepath.Join(home, ".ssh", managedConfigName)
	info, err := os.Stat(managedPath)
	if err != nil {
		t.Fatalf("stat managed file: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("managed file perms = %o, want 600", info.Mode().Perm())
	}
}

func TestEnsureIncludePreservesExistingConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatal(err)
	}
	original := "Host existing\n    HostName 1.2.3.4\n"
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}

	if err := EnsureIncludeDirective(); err != nil {
		t.Fatalf("EnsureIncludeDirective: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(sshDir, "config"))
	if !strings.Contains(string(data), original) {
		t.Fatalf("original config content lost:\n%s", data)
	}
	if !strings.Contains(string(data), "Include "+managedConfigName) {
		t.Fatalf("include directive not added:\n%s", data)
	}
}

func TestEnsureIncludeWritesThroughSymlinkedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Dotfile managers keep the real config in a repository and link it in.
	sshDir := filepath.Join(home, ".ssh")
	dotfiles := filepath.Join(home, "dotfiles")
	for _, dir := range []string{sshDir, dotfiles} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	realConfig := filepath.Join(dotfiles, "ssh_config")
	if err := os.WriteFile(realConfig, []byte("Host existing\n    HostName 1.2.3.4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(sshDir, "config")
	if err := os.Symlink(realConfig, configPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := EnsureIncludeDirective(); err != nil {
		t.Fatalf("EnsureIncludeDirective: %v", err)
	}

	info, err := os.Lstat(configPath)
	if err != nil {
		t.Fatalf("lstat config: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("~/.ssh/config was replaced by a regular file; the symlink must survive")
	}
	data, err := os.ReadFile(realConfig)
	if err != nil {
		t.Fatalf("read link target: %v", err)
	}
	if !strings.HasPrefix(string(data), "Include "+managedConfigName+"\n") {
		t.Fatalf("include directive not written to the link target:\n%s", data)
	}
}

func TestManagedIdentityFileOutsideSSHDirSurvivesRewrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if err := SaveManagedHost(SSHHost{Name: "work", Hostname: "10.0.0.5", IdentityFile: "~/keys/id_work"}); err != nil {
		t.Fatalf("SaveManagedHost(work): %v", err)
	}
	// Saving any other host rewrites the whole file from the parsed hosts,
	// which carry the identity file as an absolute path.
	if err := SaveManagedHost(SSHHost{Name: "other", Hostname: "10.0.0.6"}); err != nil {
		t.Fatalf("SaveManagedHost(other): %v", err)
	}

	hosts, err := LoadManagedHosts()
	if err != nil {
		t.Fatalf("LoadManagedHosts: %v", err)
	}
	want := filepath.Join(home, "keys", "id_work")
	for _, h := range hosts {
		if h.Name == "work" {
			if h.IdentityFile != want {
				t.Fatalf("IdentityFile = %q after rewrite, want %q", h.IdentityFile, want)
			}
			return
		}
	}
	t.Fatalf("host work missing after rewrite: %+v", hosts)
}

func TestManagedIdentityFileWithSpacesIsQuoted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if err := SaveManagedHost(SSHHost{Name: "box", Hostname: "10.0.0.5", IdentityFile: "~/my keys/id_ed25519"}); err != nil {
		t.Fatalf("SaveManagedHost: %v", err)
	}

	// Unquoted, OpenSSH aborts on the line ("extra arguments at end of line"),
	// and because the managed file is Include'd that breaks every ssh call.
	data, err := os.ReadFile(filepath.Join(home, ".ssh", managedConfigName))
	if err != nil {
		t.Fatalf("read managed config: %v", err)
	}
	if !strings.Contains(string(data), "IdentityFile \"~/my keys/id_ed25519\"\n") {
		t.Fatalf("identity file with spaces not quoted:\n%s", data)
	}

	hosts, err := LoadManagedHosts()
	if err != nil {
		t.Fatalf("LoadManagedHosts: %v", err)
	}
	want := filepath.Join(home, "my keys", "id_ed25519")
	if len(hosts) != 1 || hosts[0].IdentityFile != want {
		t.Fatalf("hosts = %+v, want IdentityFile %q", hosts, want)
	}
}

func TestLoadAllHostsDedupesManaged(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := SaveManagedHost(SSHHost{Name: "box", Hostname: "10.0.0.5", User: "ubuntu"}); err != nil {
		t.Fatalf("SaveManagedHost: %v", err)
	}

	hosts, err := LoadAllHosts()
	if err != nil {
		t.Fatalf("LoadAllHosts: %v", err)
	}

	var boxCount int
	var box SSHHost
	var haveLocalhost bool
	for _, h := range hosts {
		if h.Name == "box" {
			boxCount++
			box = h
		}
		if h.Name == "localhost" {
			haveLocalhost = true
		}
	}
	if boxCount != 1 {
		t.Fatalf("expected box exactly once (managed file is also Include'd), got %d", boxCount)
	}
	if !box.Managed {
		t.Fatalf("expected the deduped box to be the managed copy")
	}
	if !haveLocalhost {
		t.Fatalf("expected localhost to be ensured")
	}
}

func TestManagedSSHConfigWorkflowEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		t.Fatalf("mkdir .ssh: %v", err)
	}
	manualConfig := "Host manual\n    HostName 192.0.2.10\n    User admin\n"
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(manualConfig), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	managedHost := SSHHost{Name: "managed", Hostname: "192.0.2.20", User: "ubuntu", Port: "2200", PasswordAuth: true}
	if err := SaveManagedHost(managedHost); err != nil {
		t.Fatalf("SaveManagedHost: %v", err)
	}

	configData, err := os.ReadFile(filepath.Join(sshDir, "config"))
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	configText := string(configData)
	if !strings.HasPrefix(configText, "Include "+managedConfigName+"\n") {
		t.Fatalf("managed include should be first directive:\n%s", configText)
	}
	if !strings.Contains(configText, manualConfig) {
		t.Fatalf("manual config content lost:\n%s", configText)
	}

	all, err := LoadAllHosts()
	if err != nil {
		t.Fatalf("LoadAllHosts: %v", err)
	}
	var haveManual, haveManaged bool
	for _, h := range all {
		switch h.Name {
		case "manual":
			haveManual = true
			if h.Managed {
				t.Fatalf("manual host should not be marked managed: %+v", h)
			}
		case "managed":
			haveManaged = true
			if !h.Managed || !h.PasswordAuth || h.Port != "2200" {
				t.Fatalf("managed host fields not preserved: %+v", h)
			}
		}
	}
	if !haveManual || !haveManaged {
		t.Fatalf("loaded hosts missing manual=%v managed=%v: %+v", haveManual, haveManaged, all)
	}

	if err := DeleteManagedHost("managed"); err != nil {
		t.Fatalf("DeleteManagedHost: %v", err)
	}
	all, err = LoadAllHosts()
	if err != nil {
		t.Fatalf("LoadAllHosts after delete: %v", err)
	}
	for _, h := range all {
		if h.Name == "managed" {
			t.Fatalf("managed host still present after delete: %+v", all)
		}
	}
}

func TestEnsureIncludeReplacesLinkToReadOnlyTarget(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	// A config linked in from somewhere that cannot be written, as Home Manager
	// does from the Nix store.
	sshDir := filepath.Join(home, ".ssh")
	store := filepath.Join(home, "store")
	for _, dir := range []string{sshDir, store} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	realConfig := filepath.Join(store, "ssh_config")
	if err := os.WriteFile(realConfig, []byte("Host existing\n    HostName 1.2.3.4\n"), 0400); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realConfig, filepath.Join(sshDir, "config")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Chmod(store, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(store, 0700) })

	if err := EnsureIncludeDirective(); err != nil {
		t.Fatalf("EnsureIncludeDirective failed on a read-only link target, so no managed host could be saved: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(sshDir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Include "+managedConfigName) || !strings.Contains(string(data), "Host existing") {
		t.Fatalf("config after fallback:\n%s", data)
	}
}

func TestValidateHost(t *testing.T) {
	cases := []struct {
		name    string
		host    SSHHost
		wantErr bool
	}{
		{"ok", SSHHost{Name: "box", Port: "22"}, false},
		{"empty name", SSHHost{Name: ""}, true},
		{"space in name", SSHHost{Name: "my box"}, true},
		{"slash in name", SSHHost{Name: "a/b"}, true},
		{"bad port", SSHHost{Name: "box", Port: "abc"}, true},
		{"port out of range", SSHHost{Name: "box", Port: "70000"}, true},
		{"empty port ok", SSHHost{Name: "box", Port: ""}, false},
		{"space in hostname", SSHHost{Name: "box", Hostname: "my server"}, true},
		{"space in user", SSHHost{Name: "box", User: "john smith"}, true},
		// These parse back as a comment, a negated pattern, or an unbalanced quote.
		{"comment name", SSHHost{Name: "#prod"}, true},
		{"negated name", SSHHost{Name: "!prod"}, true},
		{"comment user", SSHHost{Name: "box", User: "#root"}, true},
		{"quote in identity file", SSHHost{Name: "box", IdentityFile: `~/.ssh/my"key`}, true},
		{"hash inside name ok", SSHHost{Name: "box#1"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateHost(tc.host)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateHost(%+v) err=%v, wantErr=%v", tc.host, err, tc.wantErr)
			}
		})
	}
}
