package bridge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// Run a minimal control socket. No CLI, model, or user configuration is used.
func TestWakeOnLocalSocket(t *testing.T) {
	home, err := os.MkdirTemp("", "l2-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "app-server-control")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "app-server-control.sock")
	if len(path) >= 104 {
		t.Skip("temporary socket path exceeds platform limit")
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	b := New()
	result := make(chan error, 1)
	srv := http.Server{ReadHeaderTimeout: time.Second, Handler: websocket.Handler(func(c *websocket.Conn) {
		result <- exchange(c, b.Instance())
	})}
	defer srv.Close()
	go srv.Serve(listener)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := b.Wake(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exchange(c *websocket.Conn, instance string) error {
	for _, method := range []string{"initialize", "thread/loaded/list", "mcpServerStatus/list", "thread/queue/add"} {
		var msg testRequest
		if err := websocket.JSON.Receive(c, &msg); err != nil {
			return err
		}
		if msg.Method != method {
			return fmt.Errorf("got %s, want %s", msg.Method, method)
		}
		data, err := msg.response(instance)
		if err != nil {
			return err
		}
		if err := websocket.JSON.Send(c, map[string]any{"method": "notification"}); err != nil {
			return err
		}
		if err := websocket.JSON.Send(c, map[string]any{"id": msg.ID, "result": data}); err != nil {
			return err
		}
	}
	return nil
}

type testRequest struct {
	ID     int
	Method string
	Params struct {
		ThreadID, ServerName, ClientUserMessageID string
		Input                                     []struct{ Type, Text string }
	}
}

func (msg testRequest) response(instance string) (map[string]any, error) {
	p := msg.Params
	data := map[string]any{}
	switch msg.Method {
	case "thread/loaded/list":
		data["data"] = []string{threadB}
	case "mcpServerStatus/list":
		if p.ThreadID != threadB || p.ServerName != "lana2a" {
			return nil, errors.New("unexpected status target")
		}
		data["data"] = []map[string]any{{"name": "lana2a", "tools": map[string]any{"inbox": map[string]any{"_meta": map[string]string{"lana2a.instance": instance}}}}}
	case "thread/queue/add":
		if p.ThreadID != threadB || p.ClientUserMessageID == "" || len(p.Input) != 1 || p.Input[0].Type != "text" || p.Input[0].Text != Notice {
			return nil, errors.New("unexpected wake message")
		}
		data["queuedSubmission"] = map[string]string{"clientUserMessageId": p.ClientUserMessageID}
	}
	return data, nil
}
