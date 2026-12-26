package bridge

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The test binary doubles as the Claude executable. Only the child launched
// by Install sees this invocation, so it never invokes an installed client.
func TestMain(m *testing.M) {
	if exe := os.Getenv("LANA2A_TEST_CLAUDE"); exe != "" && len(os.Args) > 1 && os.Args[1] == "mcp" {
		want := []string{"mcp", "add", "--scope", "user", "--transport", "stdio", "lana2a", "--", exe, "mcp", "claude"}
		if !slices.Equal(os.Args[1:], want) {
			os.Exit(2)
		}
		return
	}
	os.Exit(m.Run())
}

func TestInstallClaudeUserRegistration(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANA2A_TEST_CLAUDE", exe)
	t.Setenv("LANA2A_CLAUDE_BIN", exe)
	if err := Install("claude"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANA2A_CLAUDE_BIN", "relative.exe")
	if err := Install("claude"); err == nil {
		t.Fatal("installed from an untrusted relative path")
	}
	if err := Install("unknown"); err == nil {
		t.Fatal("installed an unsupported client")
	}
}

func TestCodexRegistrationAfterClientRewrite(t *testing.T) {
	// Adding and removing an unrelated server with codex mcp changes quoting,
	// reorders keys and removes the leading newline.
	const rewritten = `[mcp_servers.lana2a]
command = "/opt/lana2a"
args = ["mcp", "codex"]
env_vars = ["HOME", "PATH", "CODEX_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "APPDATA", "USERPROFILE"]
`
	for _, tc := range []struct {
		name   string
		config string
		ok     bool
	}{
		{"rewritten", rewritten, true},
		{"other server", rewritten + "[mcp_servers.other]\ncommand = 'other'\n", true},
		{"different arguments", strings.Replace(rewritten, `"codex"`, `"claude"`, 1), false},
		{"missing variable", strings.Replace(rewritten, `"HOME", `, "", 1), false},
		{"disabled", rewritten + "enabled = false\n", false},
		{"implicit server table", "[mcp_servers.lana2a.env]\nEXTRA = 'unexpected'\n", false},
		{"invalid", rewritten + "[broken", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(file, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			if err := installCodex(file, "/opt/lana2a"); (err == nil) != tc.ok {
				t.Fatalf("unexpected registration result: %v", err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != tc.config {
				t.Fatal("registration modified the existing settings", err)
			}
		})
	}
}

func TestClientHomes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("LANA2A_CLAUDE_BIN", "")
	if err := Install("codex"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex", "config.toml")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if _, err := codexHome(); err == nil {
		t.Fatal("resolved a Codex home without a user profile")
	}
	if _, err := claudeExecutable(); err == nil {
		t.Fatal("resolved a Claude executable without a user profile")
	}
	t.Setenv("CODEX_HOME", "relative")
	if err := Install("codex"); err == nil {
		t.Fatal("installed to a relative Codex home")
	}
	if err := New().Wake(t.Context()); err == nil {
		t.Fatal("accepted a relative Codex home for notification")
	}
	t.Setenv("CODEX_HOME", home)
	if err := New().Wake(t.Context()); err == nil || !strings.Contains(err.Error(), "connect") {
		t.Fatalf("missing control socket: %v", err)
	}
}

func TestInstallRejectsUnsafeConfigPaths(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, filepath.Join(blocked, "config.toml"), filepath.Join(dir, strings.Repeat("x", 300))} {
		if err := installCodex(path, "lana2a"); err == nil {
			t.Errorf("installed with invalid path %q", path)
		}
	}
}

func TestInstallPreservesReadOnlyConfig(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires unprivileged POSIX file permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("# existing preferences"), 0000); err != nil {
		t.Fatal(err)
	}
	if err := installCodex(path, "lana2a"); !os.IsPermission(err) {
		t.Fatalf("expected read error, got %v", err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	if err := installCodex(path, "lana2a"); !os.IsPermission(err) {
		t.Fatalf("expected temporary file error, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "# existing preferences" {
		t.Fatal("lost configuration after a failed installation")
	}
}
