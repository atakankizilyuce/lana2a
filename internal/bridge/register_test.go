package bridge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRegisterClaudePreservesExistingEntry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	// A matching entry must not require another Claude subprocess.
	t.Setenv("LANA2A_CLAUDE_BIN", "relative")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude.json")
	data, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
		"lana2a": map[string]any{"type": "stdio", "command": exe, "args": []string{"mcp", "claude"}, "env": map[string]string{}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Register("claude"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("changed an existing Claude server")
	}
}

func TestRegisterClaudeConflicts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("LANA2A_CLAUDE_BIN", "relative")
	if err := Register("claude"); err == nil {
		t.Fatal("accepted a relative Claude executable")
	}
	path := filepath.Join(dir, ".claude.json")
	for _, data := range []string{
		"{",
		`{"mcpServers":{"lana2a":{"type":"stdio","command":"other"}}}`,
		`{"mcpServers":{"lana2a":{"type":"http"}}}`,
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if found, err := existingClaude(); err == nil || found {
			t.Fatalf("expected a configuration conflict for %q", data)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != data {
			t.Fatal("changed an existing Claude configuration")
		}
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if found, err := existingClaude(); err != nil || found {
		t.Fatalf("unexpected server detection: %v, %v", found, err)
	}
}

func TestClaudeSetupUnavailableConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	for _, config := range []string{"", "relative", dir} {
		if config == dir {
			if err := os.Mkdir(filepath.Join(dir, ".claude.json"), 0700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("CLAUDE_CONFIG_DIR", config)
		if found, err := existingClaude(); err == nil || found {
			t.Fatalf("accepted invalid Claude configuration directory %q", config)
		}
	}
}
