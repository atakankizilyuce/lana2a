package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/atakankizilyuce/lana2a/internal/bridge"
	"github.com/atakankizilyuce/lana2a/internal/lan"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T, name string) *endpoint {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "APPDATA", "XDG_CONFIG_HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	keyring.MockInit()
	must(t, app.Init(name, "test"))
	v, err := app.Open()
	must(t, err)
	return &endpoint{Session: app.Session{Project: name, Vault: v}, init: make(chan struct{})}
}
func connect(t *testing.T, e *endpoint, decisions chan string) *mcp.ClientSession {
	t.Helper()
	return connectWithOptions(t, e, &mcp.ClientOptions{ElicitationHandler: func(ctx context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if !strings.Contains(r.Params.Message, "LANA2A") {
			t.Error("missing review preview")
		}
		select {
		case answer := <-decisions:
			return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"decision": answer}}, nil
		default:
			t.Error("unexpected elicitation")
			return &mcp.ElicitResult{Action: "cancel"}, nil
		}
	}})
}
func connectWithOptions(t *testing.T, e *endpoint, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "reviewer", Version: "1"}, opts)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	srv, err := e.server("test").Connect(t.Context(), serverSide, nil)
	must(t, err)
	t.Cleanup(func() { srv.Close() })
	cs, err := client.Connect(t.Context(), clientSide, nil)
	must(t, err)
	t.Cleanup(func() { cs.Close() })
	return cs
}
func call(t *testing.T, c *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	result, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	must(t, err)
	text := result.Content[0].(*mcp.TextContent).Text
	if result.IsError {
		t.Fatal(text)
	}
	return text
}
func TestInventoryAndNotification(t *testing.T) {
	e := setup(t, "api")
	e.codex = bridge.New()
	c := connect(t, e, nil)
	list, err := c.ListTools(t.Context(), nil)
	must(t, err)
	found := false
	for _, tool := range list.Tools {
		if tool.Name == "inbox" && tool.Meta["lana2a.instance"] == e.codex.Instance() {
			found = true
		}
	}
	if !found {
		t.Fatal("missing instance identity")
	}
	if !strings.Contains(call(t, c, "inbox", nil), "empty") {
		t.Fatal("empty inbox expected")
	}
	var out bytes.Buffer
	other := setup(t, "client")
	must(t, other.wake(t.Context(), &output{WriteCloser: buffer{&out}}))
	if !json.Valid(out.Bytes()) || !strings.Contains(out.String(), bridge.Notice) {
		t.Fatal("invalid Claude notification")
	}
}

type buffer struct{ io.Writer }

func (buffer) Close() error { return nil }

// Only enabled on an explicitly selected adapter (Compose uses an internal network).
// Two real MCP clients and two independent profiles, without model/API calls.
func TestMCPOverLAN(t *testing.T) {
	iface := os.Getenv("LANA2A_TEST_INTERFACE")
	if iface == "" {
		t.Skip("requires isolated multicast LAN")
	}
	a, b := setup(t, "frontend"), setup(t, "backend")
	a.codex = bridge.New()
	start := func(e *endpoint) *lan.Node {
		state, err := e.Vault.Load()
		must(t, err)
		n, err := lan.Start(t.Context(), iface, state.Key, state.Name, e.Project, e.Receive)
		must(t, err)
		t.Cleanup(func() { n.Close() })
		e.network = n
		return n
	}
	first, second := start(a), start(b)
	answers := make(chan string, 8)
	clientA, clientB := connect(t, a, answers), connect(t, b, answers)
	var link string
	must(t, a.Vault.Update(func(s *app.State) error { link = s.InviteLink(); return nil }))
	must(t, b.Vault.Update(func(s *app.State) error { return s.Pair("alice", link) }))
	exchange := func() {
		must(t, b.Flush(t.Context(), second))
		must(t, a.Flush(t.Context(), first))
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		exchange()
		state, err := a.Vault.Load()
		must(t, err)
		if state.Next(a.Project).Frame.Kind == "join" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("discovery timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
	answers <- "yes"
	call(t, clientA, "inbox", nil)
	exchange()
	if !strings.Contains(call(t, clientB, "peers", nil), "@alice/frontend") {
		t.Fatal("missing peer")
	}
	answers <- "yes"
	call(t, clientA, "ask", map[string]any{"target": "@backend/backend", "text": "which version?"})
	exchange()
	answers <- "yes"
	var got app.Incoming
	must(t, json.Unmarshal([]byte(call(t, clientB, "inbox", nil)), &got))
	if got.Text != "which version?" {
		t.Fatal(got)
	}
	answers <- "yes"
	call(t, clientB, "reply", map[string]any{"id": got.ID, "text": "v1"})
	exchange()
	answers <- "yes"
	if !strings.Contains(call(t, clientA, "inbox", nil), "v1") || len(answers) != 0 {
		t.Fatal("missing reply or skipped review")
	}
}

// Exercise an idle stdio session all the way from initialization to a channel
// notification. The client never sends a prompt or calls a tool.
func TestIdleChannel(t *testing.T) {
	iface := os.Getenv("LANA2A_TEST_INTERFACE")
	if iface == "" {
		t.Skip("requires isolated multicast LAN")
	}
	e := setup(t, "api")
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	must(t, e.Vault.Update(func(s *app.State) error {
		s.Interface = iface
		s.Contacts["peer"] = app.Contact{Name: "remote"}
		return nil
	}))
	server, client := net.Pipe()
	defer client.Close()
	must(t, client.SetDeadline(time.Now().Add(10*time.Second)))
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, e.Vault, e.Project, "claude", "smoke", server, server) }()
	rpc := json.NewEncoder(client)
	incoming := json.NewDecoder(client)
	must(t, rpc.Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "test", "version": "1"}}}))
	var init json.RawMessage
	must(t, incoming.Decode(&init))
	if !bytes.Contains(init, []byte("claude/channel")) {
		t.Fatal(string(init))
	}
	must(t, rpc.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}))
	request := app.Frame{Kind: "ask", From: "remote", ID: rand.Text(), Text: "unreleased content", Expires: time.Now().Add(time.Hour).Unix()}
	payload, err := json.Marshal(request)
	must(t, err)
	_, err = e.Receive("peer", payload)
	must(t, err)
	var msg json.RawMessage
	must(t, incoming.Decode(&msg))
	if !bytes.Contains(msg, []byte("notifications/claude/channel")) || !bytes.Contains(msg, []byte(bridge.Notice)) || bytes.Contains(msg, []byte(request.Text)) {
		t.Fatalf("unexpected wake %s", msg)
	}
	client.Close()
	select {
	case err := <-stopped:
		must(t, err)
	case <-ctx.Done():
		t.Fatal("server kept running after disconnect")
	}
}
