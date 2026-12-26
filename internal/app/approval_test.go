package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func unexpectedForm(t *testing.T) Review {
	t.Helper()
	return func(string, bool) (string, error) {
		t.Fatal("unexpected consent prompt")
		return "", nil
	}
}

func TestNoPromptBeforeValidDraft(t *testing.T) {
	a, _ := paired(t)
	if _, err := a.Send("@bob", "", "   ", "", unexpectedForm(t)); err == nil {
		t.Fatal("blank draft accepted")
	}
	check(t, os.Remove(filepath.Join(a.Vault.dir, "Share")))
	if _, err := a.Send("@bob", "", "See attachment", attachmentName, unexpectedForm(t)); err == nil {
		t.Fatal("missing Share folder ignored")
	}
	cancelled := errors.New("form closed")
	_, err := a.Send("@bob", "", "Valid draft", "", func(string, bool) (string, error) { return "yes", cancelled })
	if !errors.Is(err, cancelled) {
		t.Fatal("failed approval form did not cancel the draft")
	}
	for _, m := range load(t, a).Messages {
		if m.Status == queued {
			t.Fatal("cancelled draft was queued")
		}
	}
}

func TestInvalidRoutingLeavesQuestionPending(t *testing.T) {
	a, b := paired(t)
	item, err := b.Inbox(unexpectedForm(t))
	check(t, err)
	if item.Kind != "empty" {
		t.Fatal("expected empty inbox")
	}
	id, err := a.Send("@bob", "", "Which team owns this?", "", yes)
	check(t, err)
	flush(t, a, b)
	for _, decision := range []string{"later", "route invalid name"} {
		got, err := b.Inbox(func(string, bool) (string, error) { return decision, nil })
		if err == nil || got != (Incoming{}) || load(t, b).Next(b.Project).Frame.ID != id {
			t.Fatal("invalid route consumed a question")
		}
	}
}

func TestAutoReplyStillRequiresReadingConsent(t *testing.T) {
	a, b := paired(t)
	check(t, b.Vault.Update(func(s *State) error {
		if err := s.Policy("alice", "*", "auto"); err != nil {
			return err
		}
		return s.Policy("alice", b.Project, "auto-reply")
	}))
	id, err := a.Send("@bob", "", "Is the API ready?", "", yes)
	check(t, err)
	flush(t, a, b)
	reviewed := false
	_, err = b.Inbox(func(string, bool) (string, error) { reviewed = true; return "yes", nil })
	check(t, err)
	if !reviewed {
		t.Fatal("project policy did not override wildcard auto-read")
	}
	_, err = b.Send("", id, "Yes", "", unexpectedForm(t))
	check(t, err)
	flush(t, b, a)
	item, err := a.Inbox(yes)
	check(t, err)
	if item.ID != id || item.Text != "Yes" {
		t.Fatal("missing automatic answer")
	}
}

func TestConcurrentReplyInvalidatesStaleReview(t *testing.T) {
	a, b := paired(t)
	id, err := a.Send("@bob", "", "Is the job done?", "", yes)
	check(t, err)
	flush(t, a, b)
	_, err = b.Inbox(yes)
	check(t, err)
	_, err = b.Send("", id, "Obsolete answer", "", func(string, bool) (string, error) {
		_, err := b.Send("", id, "Latest answer", "", yes)
		return "yes", err
	})
	if !errors.Is(err, errStale) {
		t.Fatal("duplicate response accepted")
	}
	flush(t, b, a)
	answer, err := a.Inbox(yes)
	check(t, err)
	if answer.Text != "Latest answer" {
		t.Fatal("the older review displaced the committed answer")
	}
}
