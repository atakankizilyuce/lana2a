package bridge

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestClaudeExecutableIgnoresPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LANA2A_CLAUDE_BIN", "")
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	native := filepath.Join(bin, name)
	other := filepath.Join(home, name)
	for _, path := range []string{native, other} {
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", home)
	t.Chdir(home)
	if path, err := claudeExecutable(); err != nil || path != native {
		t.Fatalf("got %q, %v; want native install", path, err)
	}
	// Losing the native install must not cause a fallback to PATH or cwd.
	if err := os.Remove(native); err != nil {
		t.Fatal(err)
	}
	if path, _ := claudeExecutable(); path == other {
		t.Fatalf("resolved an untrusted fallback %q", path)
	}
	t.Setenv("LANA2A_CLAUDE_BIN", other)
	if path, err := claudeExecutable(); err != nil || path != other {
		t.Fatalf("got %q, %v; want explicit override", path, err)
	}
	for _, path := range []string{name, home, filepath.Join(home, "missing.exe")} {
		t.Setenv("LANA2A_CLAUDE_BIN", path)
		if _, err := claudeExecutable(); err == nil {
			t.Fatalf("accepted invalid override %q", path)
		}
	}
}
