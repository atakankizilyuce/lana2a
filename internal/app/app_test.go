package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/atakankizilyuce/lana2a/internal/lan"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func session(t *testing.T, name, project string) Session {
	dir := t.TempDir()
	for _, sub := range []string{"Share", "Received"} {
		check(t, ensureDir(filepath.Join(dir, sub)))
	}
	key := make([]byte, 32)
	rand.Read(key)
	v, err := newVault(dir, key)
	check(t, err)
	_, priv, err := ed25519.GenerateKey(nil)
	check(t, err)
	check(t, v.write(&State{Name: name, TTL: 24 * time.Hour, Key: priv, Contacts: map[string]Contact{}, Messages: map[string]Item{}}))
	return Session{v, project}
}
func load(t *testing.T, a Session) *State { s, err := a.Vault.Load(); check(t, err); return s }

type pipe struct {
	peer lan.Peer
	id   string
	dest Session
}

func (p pipe) Peers() []lan.Peer { return []lan.Peer{p.peer} }
func (p pipe) Do(_ context.Context, _ lan.Peer, data []byte) ([]byte, error) {
	return p.dest.Receive(p.id, data)
}
func flush(t *testing.T, a, b Session) {
	t.Helper()
	check(t, a.Flush(t.Context(), pipe{lan.Peer{ID: load(t, b).ID(), Project: b.Project}, load(t, a).ID(), b}))
}
func yes(string, bool) (string, error) { return "yes", nil }
func no(string, bool) (string, error)  { return "no", nil }
func paired(t *testing.T) (Session, Session) {
	a, b := session(t, "alice", "api"), session(t, "bob", "web")
	var link string
	check(t, a.Vault.Update(func(s *State) error { link = s.InviteLink(); return nil }))
	check(t, b.Vault.Update(func(s *State) error { return s.Pair("alice", link) }))
	flush(t, b, a)
	if _, err := b.Send("@alice", "", "premature", "", yes); err == nil {
		t.Fatal("unconfirmed send")
	}
	other := session(t, "charlie", "backend")
	check(t, other.Vault.Update(func(s *State) error { return s.Pair("alice", link) }))
	flush(t, other, a)
	if len(load(t, a).Messages) != 1 {
		t.Fatal("single-use link was replayed")
	}
	item, err := a.Inbox(yes)
	check(t, err)
	if item.Kind != "paired" || item.From != "bob" {
		t.Fatal(item)
	}
	flush(t, b, a)
	if load(t, b).Contacts[load(t, a).ID()].Token != "" {
		t.Fatal("pending")
	}
	return a, b
}
func TestDelivery(t *testing.T) {
	a, b := paired(t)
	id, err := a.Send("@bob/web", "", "secret test question", "", yes)
	check(t, err)
	c := b
	c.Project = "wrong"
	flush(t, a, c)
	if load(t, a).Messages[id].Status != queued {
		t.Fatal("delivered to wrong session")
	}
	original := load(t, a).Messages[id].Frame
	flush(t, a, b)
	raw, _ := json.Marshal(original)
	_, err = b.Receive(load(t, a).ID(), raw)
	check(t, err)
	if _, err = b.Receive("unpaired", raw); err == nil {
		t.Fatal("unauthorized")
	}
	if _, err = b.Send("", id, "too early", "", yes); err == nil {
		t.Fatal("no approval")
	}
	got, err := b.Inbox(func(string, bool) (string, error) { return "", errors.New("cancelled") })
	if err == nil || got.Text != "" {
		t.Fatal("cancelled request disclosed content")
	}
	got, err = b.Inbox(yes)
	check(t, err)
	if got.ID != id || got.Text != original.Text {
		t.Fatal(got)
	}
	if _, err = b.Send("", id, "secret response", "", no); err == nil {
		t.Fatal("declined send")
	}
	_, err = b.Send("", id, "final response", "", yes)
	check(t, err)
	flush(t, b, a)
	answer, err := a.Inbox(yes)
	check(t, err)
	if answer.ID != id || answer.Text != "final response" {
		t.Fatal(answer)
	}
	if _, err = b.Send("", id, "duplicate", "", yes); err == nil {
		t.Fatal("duplicate answer")
	}
	_, err = b.Receive(load(t, a).ID(), raw)
	check(t, err)
	if load(t, b).Next("web").Status != "" {
		t.Fatal("duplicate question")
	}
}
func TestRoutingPolicyFilesAndRevocation(t *testing.T) {
	a, b := paired(t)
	check(t, b.Vault.Update(func(s *State) error { return s.Policy("alice", "db", "auto") }))
	id, err := a.Send("@bob", "", "question", "", yes)
	check(t, err)
	flush(t, a, b)
	_, err = b.Inbox(func(_ string, canRoute bool) (string, error) {
		if !canRoute {
			t.Fatal("route blocked")
		}
		return "route db", nil
	})
	check(t, err)
	b.Project = "db"
	never := func(string, bool) (string, error) { t.Fatal("unexpected review"); return "", nil }
	got, err := b.Inbox(never)
	check(t, err)
	if got.ID != id {
		t.Fatal(got)
	}
	for _, file := range []string{"../state.vault", "/etc/test", ".private", "..", "bad\\name"} {
		if _, err = b.Send("", id, "file", file, never); err == nil {
			t.Fatal(file)
		}
	}
	check(t, os.WriteFile(filepath.Join(b.Vault.dir, "Share", "spec.txt"), []byte("data"), 0600))
	if _, err = b.Send("", id, "file", "spec.txt", no); err == nil {
		t.Fatal("auto file")
	}
	_, err = b.Send("", id, "file", "spec.txt", yes)
	check(t, err)
	flush(t, b, a)
	received, err := a.Inbox(yes)
	check(t, err)
	data, err := os.ReadFile(received.SavedFile)
	check(t, err)
	if string(data) != "data" {
		t.Fatal("corrupt file")
	}
	check(t, a.Vault.Update(func(s *State) error { return s.Forget("bob") }))
	if _, err = a.Send("@bob", "", "revoked", "", yes); err == nil {
		t.Fatal("still paired")
	}
}
func TestDiskAndRace(t *testing.T) {
	a, b := paired(t)
	id, err := b.Send("alice", "", "secret test", "", yes)
	check(t, err)
	flush(t, b, a)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := a.Vault.Update(func(s *State) error { s.TTL += time.Second; return nil }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if load(t, a).TTL != 24*time.Hour+8*time.Second {
		t.Fatal("lost update")
	}
	var v = *a.Vault
	path := filepath.Join(v.dir, "state.vault")
	data, err := os.ReadFile(path)
	check(t, err)
	if bytes.Contains(data, []byte("secret test")) {
		t.Fatal("plaintext")
	}
	check(t, v.Update(func(s *State) error { m := s.Messages[id]; m.Frame.Expires = 1; s.Messages[id] = m; return nil }))
	if _, ok := load(t, a).Messages[id]; ok {
		t.Fatal("expired")
	}
	data[len(data)-1] ^= 1
	check(t, os.WriteFile(path, data, 0600))
	if _, err = v.Load(); err == nil {
		t.Fatal("tampering missed")
	}
}
func TestDeclineAndSessionClaim(t *testing.T) {
	a, b := paired(t)
	_, err := b.Send("alice", "", "question", "", yes)
	check(t, err)
	flush(t, b, a)
	got, err := a.Inbox(no)
	check(t, err)
	if got.Text != "" {
		t.Fatal("decline disclosed data")
	}
	flush(t, a, b)
	got, err = b.Inbox(yes)
	check(t, err)
	if got.Kind != "decline" {
		t.Fatal(got)
	}
	for _, s := range []string{"", "\x1b[2J", "a\u202eb", strings.Repeat("a", 4097)} {
		if validText(s) {
			t.Fatal("unsafe input")
		}
	}
	one, stop, err := a.Vault.Claim("api")
	check(t, err)
	defer stop()
	two, stop2, err := a.Vault.Claim("api")
	check(t, err)
	defer stop2()
	if one == two {
		t.Fatal("duplicate session")
	}
}

func TestProjectAliases(t *testing.T) {
	a := session(t, "a", "api")
	s := load(t, a)
	dir := filepath.Join(t.TempDir(), "private-project")
	project := s.Project(dir, "codex")
	if strings.Contains(project, "private") || s.Project(dir, "codex") != project || project == s.Project(dir, "claude") {
		t.Fatal("unexpected discovery name")
	}
	check(t, s.SetProject(dir, "public"))
	if s.Project(dir, "codex") != "public" || s.SetProject("elsewhere", "PUBLIC") == nil || s.SetProject(dir, "../x") == nil {
		t.Fatal("alias validation failed")
	}
}

func TestFrameLimits(t *testing.T) {
	now := time.Now().Unix()
	good := Frame{Kind: "ask", ID: token(), From: "web", To: "api", Text: "Hello", Expires: now + 300}
	check(t, good.validate("api", now))
	for name, change := range map[string]func(*Frame){
		"unknown":     func(f *Frame) { f.Kind = "execute" },
		"join":        func(f *Frame) { f.Kind = "join" },
		"decline":     func(f *Frame) { f.Kind = "decline"; f.Parent = token() },
		"reply":       func(f *Frame) { f.Kind = "reply" },
		"parent":      func(f *Frame) { f.Parent = token() },
		"expired":     func(f *Frame) { f.Expires = now },
		"excessive":   func(f *Frame) { f.Expires = now + 86400*31 },
		"misdirected": func(f *Frame) { f.To = "elsewhere" },
		"file":        func(f *Frame) { f.File = "../private" },
		"data":        func(f *Frame) { f.Data = []byte("anonymous") },
		"size":        func(f *Frame) { f.File = "report"; f.Data = make([]byte, maxFile+1) },
	} {
		f := good
		change(&f)
		if f.validate("api", now) == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
func TestRevokedDuringReview(t *testing.T) {
	a, b := paired(t)
	_, err := a.Send("@bob", "", "test", "", yes)
	check(t, err)
	flush(t, a, b)
	result, err := b.Inbox(func(_ string, _ bool) (string, error) {
		check(t, b.Vault.Update(func(s *State) error { return s.Forget("alice") }))
		return "yes", nil
	})
	if !errors.Is(err, errStale) || result.Text != "" {
		t.Fatal("released after revocation")
	}
}
func TestProfileExpiryAndInvalidPolicy(t *testing.T) {
	s := State{Invite: "expired", InviteUntil: 1, Contacts: map[string]Contact{"peer": {Name: "test", Token: "expired", Until: 1}}}
	if !s.prune(2) || len(s.Contacts) != 0 || s.Invite != "" {
		t.Fatal("expired invite retained")
	}
	if s.Policy("nobody", "*", "auto") == nil || s.Forget("nobody") == nil {
		t.Fatal("unknown contact accepted")
	}
	if err := s.Pair("invalid", "not a link"); err == nil {
		t.Fatal("invalid invite accepted")
	}
}

func TestPolicyChangeInvalidatesApproval(t *testing.T) {
	a, b := paired(t)
	_, err := a.Send("@bob/web", "", "private question", "", yes)
	check(t, err)
	flush(t, a, b)
	changePolicy := func(mode string) Review {
		return func(string, bool) (string, error) {
			err := b.Vault.Update(func(s *State) error { return s.Policy("alice", b.Project, mode) })
			return "yes", err
		}
	}
	result, err := b.Inbox(changePolicy("auto-reply"))
	if !errors.Is(err, errStale) || result.Text != "" {
		t.Fatal("read approved under a stale policy")
	}
	check(t, b.Vault.Update(func(s *State) error { return s.Policy("alice", b.Project, "manual") }))
	item, err := b.Inbox(yes)
	check(t, err)
	if _, err := b.Send("", item.ID, "answer", "", changePolicy("auto-read")); !errors.Is(err, errStale) {
		t.Fatal("reply queued under a stale policy")
	}
	if load(t, b).Messages[item.ID].Status != processing {
		t.Fatal("stale approval consumed the question")
	}
}

func TestReplyMustMatchDirectedQuestion(t *testing.T) {
	a, b := paired(t)
	id, err := a.Send("@bob/web", "", "question", "", yes)
	check(t, err)
	expires := load(t, a).Messages[id].Frame.Expires
	reply := Frame{Kind: "reply", ID: token(), Parent: id, From: "wrong", To: a.Project, Text: "answer", Expires: expires}
	raw, err := json.Marshal(reply)
	check(t, err)
	if _, err := a.Receive(load(t, b).ID(), raw); !errors.Is(err, errInvalid) {
		t.Fatal("reply from a different project was accepted")
	}
	if load(t, a).Messages[id].Status != queued {
		t.Fatal("invalid reply removed the queued question")
	}
}
