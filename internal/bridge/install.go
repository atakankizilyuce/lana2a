package bridge

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Install registers only the selected client, at user scope. It never writes
// trust decisions or modifies the user's startup scripts.
func Install(client string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	switch client {
	case "codex":
		home, err := codexHome()
		if err != nil {
			return err
		}
		return installCodex(filepath.Join(home, "config.toml"), exe)
	case "claude":
		path, err := claudeExecutable()
		if err != nil {
			return err
		}
		cmd := exec.Command(path, "mcp", "add", "--scope", "user", "--transport", "stdio", "lana2a", "--", exe, "mcp", "claude")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	default:
		return errors.New("choose codex or claude")
	}
}

// Use native install locations, never the caller's PATH or working directory.
// For other package managers the user must identify the trusted binary.
func claudeExecutable() (string, error) {
	if path := os.Getenv("LANA2A_CLAUDE_BIN"); path != "" {
		if !validExecutable(path) {
			return "", errors.New("LANA2A_CLAUDE_BIN must be an absolute path to a trusted executable")
		}
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	candidates := []string{filepath.Join(home, ".local", "bin", "claude"), "/opt/homebrew/bin/claude", "/usr/local/bin/claude", "/usr/bin/claude"}
	if runtime.GOOS == "windows" {
		candidates = []string{filepath.Join(home, ".local", "bin", "claude.exe")}
	}
	for _, path := range candidates {
		if validExecutable(path) {
			return path, nil
		}
	}
	return "", errors.New("Claude Code not found in standard locations; set LANA2A_CLAUDE_BIN to the trusted absolute executable path")
}

func validExecutable(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(path), ".exe")
	}
	return info.Mode().Perm()&0111 != 0 && info.Mode().Perm()&0002 == 0
}

// Codex's mcp add command only supports static environment values. Forward
// variable names instead so keyring session addresses stay out of config.
func installCodex(path, exe string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var orig []byte
	if info != nil {
		if !info.Mode().IsRegular() {
			return errors.New("Codex config is not a regular file")
		}
		orig, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	}
	candidate, err := codexConfig(orig, exe)
	if err != nil {
		return fmt.Errorf("cannot add lana2a to %s; check existing server configuration: %w", path, err)
	}
	if bytes.Equal(orig, candidate) {
		return nil
	}
	f, err := os.CreateTemp(dir, "lana2a-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(candidate)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	latest, err := os.ReadFile(path)
	if (info == nil && !errors.Is(err, os.ErrNotExist)) || (info != nil && (err != nil || !bytes.Equal(latest, orig))) {
		return errors.New("Codex configuration changed during install; try again")
	}
	return os.Rename(f.Name(), path)
}

func codexConfig(orig []byte, exe string) ([]byte, error) {
	// Codex rewrites the TOML when another server changes. Compare the full
	// parsed entry, including extra options that could change how it runs.
	server := map[string]any{
		"command":  exe,
		"args":     []any{"mcp", "codex"},
		"env_vars": []any{"HOME", "PATH", "CODEX_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "APPDATA", "USERPROFILE"},
	}
	var existing map[string]any
	if err := toml.Unmarshal(orig, &existing); err != nil {
		return nil, err
	}
	servers, _ := existing["mcp_servers"].(map[string]any)
	if entry, exists := servers["lana2a"]; exists {
		if !reflect.DeepEqual(entry, server) {
			return nil, errors.New("existing Codex server conflicts with this installation")
		}
		return orig, nil
	}
	options, err := toml.Marshal(server)
	if err != nil {
		return nil, err
	}
	block := append([]byte("\n[mcp_servers.lana2a]\n"), options...)
	candidate := append(bytes.Clone(orig), block...)
	var cfg map[string]any
	if err := toml.Unmarshal(candidate, &cfg); err != nil {
		return nil, err
	}
	return candidate, nil
}
