package bridge

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/net/websocket"
)

// Run this integration test explicitly with a local Codex installation:
//
//	LANA2A_CODEX_SMOKE=1 go test ./internal/bridge -run '^TestCodexSmoke$' -count=1 -v
//
// A temporary app-server process owns the test thread. No existing daemon,
// project, credentials or LANA2A identity are used. The test provider points
// only to a closed loopback port and has no API key.
func TestCodexSmoke(t *testing.T) {
	if os.Getenv("LANA2A_CODEX_SMOKE") != "1" {
		t.Skip("set LANA2A_CODEX_SMOKE=1 to exercise a real Codex app-server")
	}
	home, err := os.MkdirTemp("", "l2-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("CODEX_HOME", home)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b := New()
	config, err := toml.Marshal(map[string]any{
		"model_provider": "offline",
		"model_providers": map[string]any{"offline": map[string]any{
			"name": "no model", "base_url": "http://127.0.0.1:1/v1", "wire_api": "responses", "requires_openai_auth": false,
		}},
		"analytics": map[string]bool{"enabled": false},
		"mcp_servers": map[string]any{"lana2a": map[string]any{
			"command": exe, "args": []string{"-test.run=^TestCodexFixture$"},
			"env": map[string]string{"LANA2A_MCP_FIXTURE": b.Instance()},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), config, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codex", "app-server", "--listen", "unix://")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "USERPROFILE=" + home, "CODEX_HOME=" + home}
	if sys := os.Getenv("SystemRoot"); sys != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+sys)
	}
	cmd.Dir = home
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	path := filepath.Join(home, "app-server-control", "app-server-control.sock")
	var c net.Conn
	for {
		c, err = (&net.Dialer{}).DialContext(ctx, "unix", path)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	cfg, err := websocket.NewConfig("ws://localhost/", "http://localhost/")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := websocket.NewClient(cfg, c)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	rpc := &session{conn: ws}
	if err := rpc.call("initialize", map[string]any{
		"clientInfo":   map[string]string{"name": "lana2a_smoke", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}, nil); err != nil {
		t.Fatal(err)
	}
	var created struct{ Thread struct{ ID string } }
	if err := rpc.call("thread/start", map[string]string{"cwd": home}, &created); err != nil {
		t.Fatal(err)
	}
	for {
		var tools status
		err := rpc.call("mcpServerStatus/list", map[string]string{"threadId": created.Thread.ID, "serverName": "lana2a"}, &tools)
		if err == nil && len(tools.Data) == 1 && tools.Data[0].Tools.Inbox.Meta.Instance == b.Instance() {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("fixture never registered its inbox metadata", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := b.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if b.thread != created.Thread.ID {
		t.Fatal("notice went to another thread")
	}
}

// Codex launches the same test binary as a minimal, inert MCP server.
func TestCodexFixture(t *testing.T) {
	label := os.Getenv("LANA2A_MCP_FIXTURE")
	if label == "" {
		t.Skip("MCP fixture subprocess only")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "lana2a", Version: "smoke"}, nil)
	server.AddTool(&mcp.Tool{Name: "inbox", Meta: mcp.Meta{"lana2a.instance": label}, InputSchema: map[string]string{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	if err := server.Run(t.Context(), &mcp.StdioTransport{}); err != nil {
		t.Fatal(err)
	}
}
