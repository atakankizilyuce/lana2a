package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/atakankizilyuce/lana2a/internal/bridge"
	"github.com/atakankizilyuce/lana2a/internal/lan"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type inventory []lan.Peer

func (p inventory) Peers() []lan.Peer { return p }
func (inventory) Do(context.Context, lan.Peer, []byte) ([]byte, error) {
	return nil, errors.New("unexpected network request")
}

func TestDirectorySeparatesTrustedAndDiscoveredSessions(t *testing.T) {
	e := setup(t, "web")
	s, err := e.Vault.Load()
	must(t, err)
	e.network = inventory{
		{ID: s.ID(), Name: "myself", Project: "other"},
		{ID: "a", Name: "unverified-name", Project: "service"},
		{ID: "b", Name: "waiting", Project: "client"},
		{ID: "c", Name: "alice", Project: "lab"},
	}
	must(t, e.Vault.Update(func(s *app.State) error {
		s.Contacts["a"] = app.Contact{Name: "trusted"}
		s.Contacts["b"] = app.Contact{Name: "pending", Token: rand.Text(), Until: time.Now().Add(time.Minute).Unix()}
		s.Contacts["d"] = app.Contact{Name: "away"}
		return nil
	}))
	var got directory
	must(t, json.Unmarshal([]byte(call(t, connect(t, e, nil), "peers", nil)), &got))
	want := directory{
		Project:          e.Project,
		Paired:           []string{"@away", "@trusted"},
		Online:           []string{"@trusted/service"},
		NearbyUnverified: []string{"alice", "waiting"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCodexToolCallsStayWithOriginalThread(t *testing.T) {
	e := setup(t, "web")
	e.network = inventory{}
	e.codex = bridge.New()
	c := connect(t, e, nil)
	const first = "11111111-1111-4111-8111-111111111111"
	const second = "22222222-2222-4222-8222-222222222222"
	invoke := func(name, thread string, args map[string]any, reason string) {
		t.Helper()
		res, err := c.CallTool(t.Context(), &mcp.CallToolParams{
			Name: name, Arguments: args, Meta: mcp.Meta{"threadId": thread},
		})
		must(t, err)
		if res.IsError != (reason != "") || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, reason) {
			t.Fatalf("%s returned an unexpected binding result: %v", name, res.Content)
		}
	}
	invoke("peers", first, map[string]any{}, "")
	invoke("peers", second, map[string]any{}, "thread changed")
	invoke("inbox", second, map[string]any{}, "thread changed")
	invoke("ask", second, map[string]any{"target": "@bob", "text": "test"}, "thread changed")
	invoke("reply", second, map[string]any{"id": "x", "text": "test"}, "thread changed")
	invoke("reply", first, map[string]any{"id": "", "text": "test"}, "missing question ID")
	invoke("inbox", first, map[string]any{}, "")
}

func TestReviewFailsClosed(t *testing.T) {
	for _, action := range []string{"unsupported", "cancel", "decline", "accept"} {
		t.Run(action, func(t *testing.T) {
			e := setup(t, "web")
			must(t, e.Vault.Update(func(s *app.State) error {
				s.Contacts["peer"] = app.Contact{Name: "bob"}
				return nil
			}))
			question := app.Frame{ID: rand.Text(), Kind: "ask", From: "api", Text: "private sample", Expires: time.Now().Add(time.Hour).Unix()}
			raw, err := json.Marshal(question)
			must(t, err)
			_, err = e.Receive("peer", raw)
			must(t, err)
			c := connectWithOptions(t, e, reviewOptions(t, action))
			res, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: "inbox", Arguments: map[string]any{}})
			must(t, err)
			checkUnapprovedQuestion(t, e, question, action, res)
		})
	}
}

func reviewOptions(t *testing.T, action string) *mcp.ClientOptions {
	t.Helper()
	opts := &mcp.ClientOptions{}
	if action == "unsupported" {
		return opts
	}
	opts.ElicitationHandler = func(_ context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if !strings.Contains(r.Params.Message, "route PROJECT") {
			t.Error("undirected question cannot be routed")
		}
		return &mcp.ElicitResult{Action: action, Content: map[string]any{}}, nil
	}
	return opts
}

func checkUnapprovedQuestion(t *testing.T, e *endpoint, question app.Frame, action string, res *mcp.CallToolResult) {
	t.Helper()
	encoded, err := json.Marshal(res)
	must(t, err)
	if strings.Contains(string(encoded), question.Text) {
		t.Fatal("unapproved text reached the model")
	}
	s, err := e.Vault.Load()
	must(t, err)
	if action == "decline" {
		if res.IsError || s.Next(e.Project).Status != "" {
			t.Fatal("explicit decline did not consume the question")
		}
		return
	}
	if !res.IsError || s.Next(e.Project).Frame.ID != question.ID {
		t.Fatal("incomplete approval changed pending state")
	}
}

func TestServeRejectsInvalidSetupAndReleasesClaim(t *testing.T) {
	e := setup(t, "web")
	for _, tc := range []struct{ base, client string }{
		{"invalid/project", "codex"}, {"web", "unknown"}, {"web", "codex"},
	} {
		if err := Serve(t.Context(), e.Vault, tc.base, tc.client, "test"); err == nil {
			t.Fatal("unexpected server startup")
		}
		project, release, err := e.Vault.Claim(e.Project)
		must(t, err)
		release()
		if project != e.Project {
			t.Fatal("failed startup retained the project lock")
		}
	}
}

func TestCancelledNotificationBeforeInitialization(t *testing.T) {
	e := setup(t, "web")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	e.notify(ctx, nil)
	e.codex = bridge.New()
	t.Setenv("CODEX_HOME", t.TempDir())
	if err := e.wake(t.Context(), nil); err == nil {
		t.Fatal("missing daemon acknowledged a wake")
	}
}
