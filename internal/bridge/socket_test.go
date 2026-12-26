package bridge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// Run a minimal control socket. No CLI, model, or user configuration is used.
func controlSocket(t *testing.T, handler http.Handler) string {
	t.Helper()
	home, err := os.MkdirTemp("", "l2-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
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
	t.Cleanup(func() { _ = listener.Close() })
	srv := http.Server{ReadHeaderTimeout: time.Second, Handler: handler}
	t.Cleanup(func() { _ = srv.Close() })
	go srv.Serve(listener)
	return path
}

func TestWakeOnLocalSocket(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stopAt    string
		reply     map[string]any
		wantError string
	}{
		{"accepted", "", nil, ""},
		{"denied handshake", "initialize", map[string]any{"error": "disabled"}, "initialize"},
		{"inventory unavailable", "thread/loaded/list", map[string]any{"error": "unavailable"}, "thread/loaded/list"},
		{"partial inventory", "thread/loaded/list", map[string]any{"result": map[string]string{"nextCursor": "more"}}, "incomplete"},
		{"bad server metadata", "mcpServerStatus/list", map[string]any{"result": "bad metadata"}, "unmarshal"},
		{"queue rejected", "thread/queue/add", map[string]any{"error": "busy"}, "thread/queue/add"},
		{"wrong receipt", "thread/queue/add", map[string]any{"result": map[string]any{}}, "acknowledgment"},
		{"closed connection", "initialize", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := New()
			result := make(chan error, 1)
			controlSocket(t, websocket.Handler(func(c *websocket.Conn) {
				result <- exchange(c, b.Instance(), tc.stopAt, tc.reply)
			}))
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := b.Wake(ctx)
			if tc.stopAt == "" && err != nil {
				t.Fatal(err)
			}
			if tc.stopAt != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("expected %q, got %v", tc.wantError, err)
			}
			awaitExchange(t, ctx, result)
		})
	}
}

func awaitExchange(t *testing.T, ctx context.Context, result <-chan error) {
	t.Helper()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("control socket did not complete the exchange")
	}
}

func TestCallAfterDisconnect(t *testing.T) {
	path := controlSocket(t, websocket.Handler(func(c *websocket.Conn) {
		var request testRequest
		_ = websocket.JSON.Receive(c, &request)
	}))
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	cfg, err := websocket.NewConfig("ws://localhost/", "http://localhost/")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := websocket.NewClient(cfg, conn)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	rpc := session{conn: ws}
	if err := rpc.call("thread/loaded/list", nil, nil); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed transport error, got %v", err)
	}
}

func TestWakeCancellationInterruptsHandshake(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	controlSocket(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	err := New().Wake(ctx)
	if err == nil || !strings.Contains(err.Error(), "handshake") || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("expected handshake interrupted by cancellation, got %v (%v)", err, ctx.Err())
	}
}

func exchange(c *websocket.Conn, instance, stopAt string, reply map[string]any) error {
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
		if method == stopAt && reply == nil {
			return nil
		}
		if method == stopAt {
			reply["id"] = msg.ID
			return websocket.JSON.Send(c, reply)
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
