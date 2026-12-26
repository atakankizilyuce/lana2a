package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

const attachmentName = "contract.json"

func stage(t *testing.T, sender Session, data []byte) {
	t.Helper()
	check(t, os.WriteFile(filepath.Join(sender.Vault.dir, "Share", attachmentName), data, 0600))
}

func checkEmptyDownloads(t *testing.T, recipient Session) {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(recipient.Vault.dir, "Received"))
	check(t, err)
	if len(files) > 0 {
		t.Fatal("a file was saved without approval")
	}
}

func TestAttachmentUsesReviewedSnapshot(t *testing.T) {
	sender, recipient := paired(t)
	check(t, recipient.Vault.Update(func(s *State) error { return s.Policy("alice", "*", "auto") }))
	original := []byte(`{"version":1}`)
	stage(t, sender, original)
	summary := fmt.Sprintf("%s (%d bytes, SHA-256 %x)", attachmentName, len(original), sha256.Sum256(original))
	id, err := sender.Send("@bob/web", "", "Review this contract", attachmentName, func(preview string, _ bool) (string, error) {
		if !strings.Contains(preview, summary) {
			t.Fatal("send preview does not identify the staged bytes")
		}
		// An editor saves a new revision while the original is under review.
		stage(t, sender, []byte(`{"version":2}`))
		return "yes", nil
	})
	check(t, err)
	flush(t, sender, recipient)
	checkEmptyDownloads(t, recipient)
	item, err := recipient.Inbox(func(preview string, _ bool) (string, error) {
		if !strings.Contains(preview, summary) {
			t.Fatal("recipient preview differs from the approved revision")
		}
		return "yes", nil
	})
	check(t, err)
	want := filepath.Join(recipient.Vault.dir, "Received", id+"-"+attachmentName+".download")
	if item.SavedFile != want {
		t.Fatalf("unexpected download path %q", item.SavedFile)
	}
	data, err := os.ReadFile(want)
	check(t, err)
	if !bytes.Equal(data, original) {
		t.Fatal("received an unreviewed revision")
	}
	if len(load(t, sender).Messages[id].Frame.Data) != 0 || len(load(t, recipient).Messages[id].Frame.Data) != 0 {
		t.Fatal("vault retained attachment bytes after delivery and acceptance")
	}
}

func TestAttachmentCancellationAndDenialOverrideAutoRead(t *testing.T) {
	a, b := paired(t)
	check(t, b.Vault.Update(func(s *State) error { return s.Policy("alice", "web", "auto") }))
	stage(t, a, []byte("sample"))
	id, err := a.Send("@bob/web", "", "Review this document", attachmentName, yes)
	check(t, err)
	flush(t, a, b)
	item, err := b.Inbox(func(string, bool) (string, error) { return "", errors.New("form closed") })
	if err == nil || item != (Incoming{}) || load(t, b).Messages[id].Status != pending {
		t.Fatal("closing the approval form should leave the attachment pending and undisclosed")
	}
	checkEmptyDownloads(t, b)
	item, err = b.Inbox(no)
	check(t, err)
	if item != (Incoming{Kind: "declined"}) {
		t.Fatal("decline exposed request data")
	}
	checkEmptyDownloads(t, b)
	finished := load(t, b).Messages[id]
	if finished.Status != done || finished.Frame.Text != "" || len(finished.Frame.Data) != 0 {
		t.Fatal("declined request retained its payload")
	}
	flush(t, b, a)
	reply, err := a.Inbox(yes)
	check(t, err)
	if reply.Kind != "decline" || reply.ID != id || reply.Text != "Declined" || reply.SavedFile != "" {
		t.Fatal("unexpected decline response")
	}
}

func TestAttachmentExpiresDuringApproval(t *testing.T) {
	a, b := paired(t)
	stage(t, a, []byte("sample"))
	id, err := a.Send("@bob/web", "", "Check before noon", attachmentName, yes)
	check(t, err)
	flush(t, a, b)
	item, err := b.Inbox(func(string, bool) (string, error) {
		// Simulate passing the deadline without sleeping or changing the system clock.
		return "yes", b.Vault.Update(func(s *State) error {
			m := s.Messages[id]
			m.Frame.Expires = 1
			s.Messages[id] = m
			return nil
		})
	})
	if !errors.Is(err, errStale) || item != (Incoming{}) {
		t.Fatal("expired approval released a pending attachment")
	}
	checkEmptyDownloads(t, b)
	if _, ok := load(t, b).Messages[id]; ok {
		t.Fatal("expired request was not pruned")
	}
}

func TestForgetCancelsQueuedDeliveryAndOutstandingReview(t *testing.T) {
	a, b := paired(t)
	id, err := a.Send("@bob", "", "First request", "", yes)
	check(t, err)
	stage(t, a, []byte("sample"))
	_, err = a.Send("@bob", "", "Second request", attachmentName, func(string, bool) (string, error) {
		return "yes", a.Vault.Update(func(s *State) error { return s.Forget("bob") })
	})
	if !errors.Is(err, errStale) {
		t.Fatal("accepted approval for a revoked contact")
	}
	if _, ok := load(t, a).Messages[id]; ok {
		t.Fatal("queued request survived revocation")
	}
	flush(t, a, b)
	if load(t, b).Next(b.Project).Status != "" {
		t.Fatal("delivered a request after revocation")
	}
}

func TestShareRejectsOversizedFileBeforeReview(t *testing.T) {
	a, _ := paired(t)
	stage(t, a, make([]byte, maxFile+1))
	_, err := a.Send("@bob", "", "Review file", attachmentName, func(string, bool) (string, error) {
		t.Fatal("oversized file reached the approval form")
		return "", nil
	})
	if err == nil {
		t.Fatal("oversized file was queued")
	}
}

// Keep the process-wide keyring mock and home overrides scoped to one serial
// test. No actual desktop credential store or network listener is involved.
func TestOfflineDeliveryAfterKeyringRecovery(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	check(t, Init("alice", "test-adapter"))
	vault, err := Open()
	check(t, err)
	alice := Session{vault, "api"}
	bob := session(t, "bob", "web")
	aliceID, bobID := load(t, alice).ID(), load(t, bob).ID()
	check(t, vault.Update(func(s *State) error { s.Contacts[bobID] = Contact{Name: "bob"}; return nil }))
	check(t, bob.Vault.Update(func(s *State) error { s.Contacts[aliceID] = Contact{Name: "alice"}; return nil }))
	const question = "What is the sample response?"
	id, err := alice.Send("@bob/web", "", question, "", yes)
	check(t, err)
	check(t, alice.Flush(t.Context(), pipe{}))
	if load(t, alice).Messages[id].Status != queued {
		t.Fatal("offline request lost its queued state")
	}

	restoreMockKey(t)
	reopened, err := Open()
	check(t, err)
	next := Session{reopened, "another-project"}
	if load(t, next).ID() != aliceID {
		t.Fatal("reopening replaced the original identity")
	}
	flush(t, next, bob)
	got, err := bob.Inbox(yes)
	check(t, err)
	if got.ID != id || got.Text != question || got.From != "@alice/api" {
		t.Fatal("delivery lost its original sender project or payload")
	}
	if m := load(t, next).Messages[id]; m.Status != delivered || m.Frame.Text != "" {
		t.Fatal("acknowledged delivery retained queued text")
	}
}

func restoreMockKey(t *testing.T) {
	t.Helper()
	const service, user = "lana2a", "profile-v1"
	original, err := keyring.Get(service, user)
	check(t, err)
	check(t, keyring.Delete(service, user))
	if _, err := Open(); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("missing vault key was silently replaced")
	}
	if err := Init("newidentity", "test-adapter"); err == nil {
		t.Fatal("reinitialization replaced an existing vault")
	}
	check(t, keyring.Set(service, user, original))
}

func TestExistingDownloadSurvivesAnotherSave(t *testing.T) {
	a, b := paired(t)
	stage(t, a, []byte("new data"))
	id, err := a.Send("@bob/web", "", "See attached", attachmentName, yes)
	check(t, err)
	flush(t, a, b)
	path := filepath.Join(b.Vault.dir, "Received", id+"-"+attachmentName+".download")
	check(t, os.WriteFile(path, []byte("previous download"), 0600))
	item, err := b.Inbox(yes)
	if !errors.Is(err, os.ErrExist) || item != (Incoming{}) {
		t.Fatal("a conflicting save must not complete the review")
	}
	data, err := os.ReadFile(path)
	check(t, err)
	if string(data) != "previous download" || load(t, b).Messages[id].Status != pending {
		t.Fatal("a failed save overwrote a download or consumed a pending item")
	}
}

func TestInitialQuestionRequiresConsentUnderAutoPolicy(t *testing.T) {
	a, b := paired(t)
	check(t, a.Vault.Update(func(s *State) error { return s.Policy("bob", "*", "auto") }))
	stage(t, a, []byte("sample"))
	for _, file := range []string{"", attachmentName} {
		if _, err := a.Send("@bob", "", "Check this contract", file, no); err == nil {
			t.Fatal("queued an initial question without consent")
		}
	}
	flush(t, a, b)
	if load(t, b).Next(b.Project).Status != "" {
		t.Fatal("a declined question reached the other peer")
	}
}
