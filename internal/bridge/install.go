package bridge

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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
		cmd := exec.Command("claude", "mcp", "add", "--scope", "user", "--transport", "stdio", "lana2a", "--", exe, "mcp", "claude")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	default:
		return errors.New("choose codex or claude")
	}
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
	options, err := toml.Marshal(map[string]any{
		"command":  exe,
		"args":     []string{"mcp", "codex"},
		"env_vars": []string{"HOME", "PATH", "CODEX_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "APPDATA", "USERPROFILE"},
	})
	if err != nil {
		return err
	}
	block := append([]byte("\n[mcp_servers.lana2a]\n"), options...)
	if bytes.Contains(orig, block) {
		return nil
	}
	candidate := append(bytes.Clone(orig), block...)
	var cfg map[string]any
	if err := toml.Unmarshal(candidate, &cfg); err != nil {
		return fmt.Errorf("cannot add lana2a to %s; check existing server configuration: %w", path, err)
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
