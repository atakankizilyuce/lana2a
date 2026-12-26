package bridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// Register preserves existing user settings on repeated setup runs. Claude
// Code rejects duplicate adds, so check its user-scoped entry before invoking
// its installer. Never remove an existing server to resolve a conflict.
func Register(client string) error {
	if client == "claude" {
		exists, err := existingClaude()
		if err != nil || exists {
			return err
		}
	}
	return Install(client)
}

func existingClaude() (bool, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false, err
		}
		dir = home
	}
	if !filepath.IsAbs(dir) {
		return false, errors.New("Claude configuration directory must be absolute")
	}
	data, err := os.ReadFile(filepath.Join(dir, ".claude.json"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var cfg struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return false, errors.New("cannot read Claude Code user settings")
	}
	entry, ok := cfg.Servers["lana2a"]
	if !ok {
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	var server struct {
		Type, Command string
		Args          []string
		Env           map[string]string
	}
	if json.Unmarshal(entry, &server) != nil || server.Type != "stdio" ||
		server.Command != exe || !slices.Equal(server.Args, []string{"mcp", "claude"}) || len(server.Env) != 0 {
		return false, errors.New("existing Claude Code server conflicts with this installation, review it before retrying")
	}
	return true, nil
}
