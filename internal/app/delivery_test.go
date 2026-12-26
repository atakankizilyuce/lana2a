package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atakankizilyuce/lana2a/internal/lan"
)

// A synthetic link can interrupt discovery or drop an acknowledgement without
// timers, goroutines, or changes to the real network.
type testLink struct {
	pipe
	onDiscovery func()
	dropAck     bool
}

func (link testLink) Peers() []lan.Peer {
	if link.onDiscovery != nil {
		link.onDiscovery()
	}
	return link.pipe.Peers()
}

func (link testLink) Do(ctx context.Context, peer lan.Peer, data []byte) ([]byte, error) {
	ack, err := link.pipe.Do(ctx, peer, data)
	if link.dropAck && err == nil {
		return nil, context.DeadlineExceeded
	}
	return ack, err
}

func connect(t *testing.T, from, to Session) testLink {
	t.Helper()
	return testLink{pipe: pipe{peer: lan.Peer{ID: load(t, to).ID(), Project: to.Project}, id: load(t, from).ID(), dest: to}}
}

func invite(t *testing.T, host Session) string {
	t.Helper()
	var link string
	check(t, host.Vault.Update(func(s *State) error { link = s.InviteLink(); return nil }))
	return link
}

func TestDeclinedInvitationCannotCompleteOnRetry(t *testing.T) {
	a, b := session(t, "alice", "api"), session(t, "bob", "web")
	link := invite(t, a)
	check(t, b.Vault.Update(func(s *State) error { return s.Pair("alice", link) }))
	if err := b.Vault.Update(func(s *State) error { return s.Pair("alice", link) }); err == nil {
		t.Fatal("duplicate invitation accepted")
	}
	flush(t, b, a)
	flush(t, b, a)
	if len(load(t, a).Messages) != 1 {
		t.Fatal("duplicate pairing prompt")
	}
	item, err := a.Inbox(no)
	check(t, err)
	if item.Kind != "declined" {
		t.Fatal("unexpected approval result")
	}
	flush(t, b, a)
	if len(load(t, a).Contacts) != 0 || load(t, b).Contacts[load(t, a).ID()].Token == "" {
		t.Fatal("retry completed a declined pairing")
	}
}

func TestReplacingAnInviteAndConflictingAliases(t *testing.T) {
	a, b := paired(t)
	old, active := invite(t, a), invite(t, a)
	// The first guest has a unique name but an obsolete link. The second
	// has the current link but would replace an existing contact.
	for name, link := range map[string]string{"charlie": old, "bob": active} {
		guest := load(t, session(t, name, "other"))
		check(t, guest.Pair("alice", link))
		_, contact := guest.Lookup("alice")
		packet, err := json.Marshal(Frame{Kind: "join", ID: contact.Token, Text: contact.Token, From: guest.Name, Expires: contact.Until})
		check(t, err)
		if _, err := a.Receive(guest.ID(), packet); err == nil {
			t.Fatal("obsolete invite or duplicate alias accepted")
		}
	}
	current := load(t, a)
	id, _ := current.Lookup("bob")
	if id != load(t, b).ID() || current.Invite == "" {
		t.Fatal("failed pairing replaced an existing contact or consumed the active invitation")
	}
}

func TestPairingAliasChangedWhileReviewing(t *testing.T) {
	a, b, c := session(t, "alice", "api"), session(t, "bob", "web"), session(t, "charlie", "db")
	link := invite(t, a)
	check(t, b.Vault.Update(func(s *State) error { return s.Pair("alice", link) }))
	flush(t, b, a)
	otherLink := invite(t, c)
	_, err := a.Inbox(func(string, bool) (string, error) {
		return "yes", a.Vault.Update(func(s *State) error { return s.Pair("bob", otherLink) })
	})
	if err == nil {
		t.Fatal("pairing reused an alias assigned during review")
	}
	if id, _ := load(t, a).Lookup("bob"); id != load(t, c).ID() {
		t.Fatal("new contact was replaced")
	}
}

func TestQueueAndWireValidation(t *testing.T) {
	a, b := paired(t)
	peer := load(t, b).ID()
	s := load(t, a)
	if err := s.Policy("bob", "api", "unsupported"); !errors.Is(err, errInvalid) {
		t.Fatal("unsupported policy accepted")
	}
	bad := Frame{Kind: "ask", From: "web", ID: token(), Text: "expired", Expires: 1}
	if err := s.Queue(peer, bad); !errors.Is(err, errInvalid) {
		t.Fatal("queued an expired request")
	}
	raw, err := json.Marshal(bad)
	check(t, err)
	for _, packet := range [][]byte{raw, []byte("incomplete")} {
		if _, err := a.Receive(peer, packet); !errors.Is(err, errInvalid) {
			t.Fatal("stored an invalid packet")
		}
	}
	ask := bad
	ask.Expires = time.Now().Add(time.Hour).Unix()
	if err := s.Queue("unknown", ask); !errors.Is(err, errInvalid) {
		t.Fatal("queued for a missing contact")
	}
	reply := Frame{ID: token(), Kind: "reply", Parent: ask.ID, From: "web", To: "api", Text: "ok", Expires: ask.Expires}
	raw, err = json.Marshal(reply)
	check(t, err)
	if _, err := a.Receive(peer, raw); !errors.Is(err, errInvalid) {
		t.Fatal("accepted a reply to a nonexistent request")
	}
}

func TestFullQueueRollsBackDecline(t *testing.T) {
	a, b := paired(t)
	peer := load(t, a).ID()
	id, err := a.Send("@bob", "", "Keep this pending", "", yes)
	check(t, err)
	flush(t, a, b)
	next := Frame{ID: token(), Kind: "ask", From: "api", Text: "next", Expires: time.Now().Add(time.Hour).Unix()}
	check(t, b.Vault.Update(func(s *State) error {
		for len(s.Messages) < 1024 {
			f := next
			f.From = b.Project
			f.ID = token()
			if err := s.Queue(peer, f); err != nil {
				return err
			}
		}
		return nil
	}))
	packet, err := json.Marshal(next)
	check(t, err)
	if _, err := b.Receive(peer, packet); err == nil {
		t.Fatal("incoming item exceeded queue limit")
	}
	if _, err := b.Inbox(no); err == nil {
		t.Fatal("decline reported success despite no room for a response")
	}
	if m := load(t, b).Next(b.Project); m.Frame.ID != id || m.Frame.Text != "Keep this pending" {
		t.Fatal("failed decline consumed the original question")
	}
}

func TestLostAcknowledgementRetriesExactlyOnce(t *testing.T) {
	a, b := paired(t)
	id, err := a.Send("@bob", "", "hello", "", yes)
	check(t, err)
	link := connect(t, a, b)
	link.dropAck = true
	check(t, a.Flush(t.Context(), link))
	if load(t, a).Messages[id].Status != queued || load(t, b).Messages[id].Status != pending {
		t.Fatal("unexpected state after losing acknowledgement")
	}
	flush(t, a, b)
	if load(t, a).Messages[id].Status != delivered || len(load(t, b).Messages) != 1 {
		t.Fatal("retry was not deduplicated")
	}
}

func TestFlushRechecksAfterDiscovery(t *testing.T) {
	a, b := paired(t)
	_, err := a.Send("@bob", "", "question", "", yes)
	check(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	link := connect(t, a, b)
	if err := a.Flush(ctx, link); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled flush did not stop")
	}
	path := filepath.Join(a.Vault.dir, vaultFilename)
	link.onDiscovery = func() { check(t, os.Rename(path, path+".backup")) }
	if err := a.Flush(t.Context(), link); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("flush ignored missing profile")
	}
	check(t, os.Rename(path+".backup", path))
	link.onDiscovery = func() { check(t, a.Vault.Update(func(s *State) error { return s.Forget("bob") })) }
	check(t, a.Flush(t.Context(), link))
	if len(load(t, b).Messages) != 0 {
		t.Fatal("a stale queue snapshot was delivered")
	}
}

func TestPairingAcknowledgementNeedsLocalCommit(t *testing.T) {
	a, b := session(t, "alice", "api"), session(t, "bob", "web")
	link := invite(t, a)
	check(t, b.Vault.Update(func(s *State) error { return s.Pair("alice", link) }))
	flush(t, b, a)
	_, err := a.Inbox(yes)
	check(t, err)
	network := connect(t, b, a)
	path := filepath.Join(b.Vault.dir, vaultFilename)
	network.onDiscovery = func() { check(t, os.Rename(path, path+".backup")) }
	if err := b.Flush(t.Context(), network); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("uncommitted acknowledgement reported success")
	}
	check(t, os.Rename(path+".backup", path))
	flush(t, b, a)
	if _, err := b.Send("@alice", "", "hello", "", yes); err != nil {
		t.Fatal("pairing did not recover", err)
	}
}
