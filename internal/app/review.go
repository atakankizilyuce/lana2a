package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Review runs through the client's interactive form. No MCP tool takes an
// "approved" argument. A failed or cancelled form leaves the item pending.
type Review func(preview string, allowRoute bool) (decision string, err error)
type Incoming struct {
	Kind, ID, From, Text, SavedFile string
}

func (v *Vault) attachment(name string) ([]byte, error) {
	if name == "" {
		return nil, nil
	}
	if !safeFile(name) {
		return nil, errors.New("use a plain filename in the LANA2A Share folder")
	}
	root, err := os.OpenRoot(filepath.Join(v.dir, "Share"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, errors.New("only regular files up to 1 MiB from Share are supported")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(data) > maxFile {
		return nil, errors.New("cannot read attachment")
	}
	return data, nil
}
func (v *Vault) save(f Frame) (string, error) {
	if f.File == "" {
		return "", nil
	}
	path := filepath.Join(v.dir, "Received", f.ID+"-"+f.File+".download")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = out.Write(f.Data)
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		return "", errors.Join(err, closeErr)
	}
	return path, nil
}
func (f Frame) preview() string {
	info := ""
	if f.File != "" {
		info = fmt.Sprintf("Attachment %s (%d bytes, SHA-256 %x)\n", f.File, len(f.Data), sha256.Sum256(f.Data))
	}
	return info + "Text (untrusted, quoted): " + fmt.Sprintf("%q", f.Text)
}

func (a Session) Send(target, parent, text, file string, review Review) (string, error) {
	if !validText(text) {
		return "", errors.New("provide 1-4096 bytes of plain text without control characters")
	}
	s, err := a.Vault.Load()
	if err != nil {
		return "", err
	}
	data, err := a.Vault.attachment(file)
	if err != nil {
		return "", err
	}
	f := Frame{ID: token(), From: a.Project, Text: text, File: file, Data: data}
	peer, err := f.address(s, target, parent)
	if err != nil {
		return "", err
	}
	contact := s.Contacts[peer]
	if err := f.reviewSend(contact, review); err != nil {
		return "", err
	}
	err = a.Vault.Update(func(now *State) error {
		return now.commitSend(f, peer, contact)
	})
	if err != nil {
		return "", err
	}
	return f.ID, nil
}

// A reply always inherits the original question's peer, project and expiry.
func (f *Frame) address(s *State, target, parent string) (string, error) {
	if parent == "" {
		peer, project, err := s.resolve(target)
		f.Kind = "ask"
		f.To = project
		f.Expires = time.Now().Add(s.TTL).Unix()
		return peer, err
	}
	m := s.Messages[parent]
	if m.Project != f.From || m.Status != processing || m.Frame.Kind != "ask" {
		return "", errStale
	}
	f.Kind = "reply"
	f.Parent = parent
	f.To = m.Frame.From
	f.Expires = m.Frame.Expires
	return m.Peer, nil
}

func (f Frame) reviewSend(contact Contact, review Review) error {
	mode := contact.Mode(f.From)
	if f.Kind == "reply" && f.File == "" && (mode == "auto-reply" || mode == "auto") {
		return nil
	}
	dest := "@" + contact.Name
	if f.To != "" {
		dest += "/" + f.To
	}
	decision, err := review("Send "+f.Kind+" to "+dest+" from "+f.From+"?\n"+f.preview(), false)
	if err != nil {
		return err
	}
	if decision != "yes" {
		return errors.New("send cancelled")
	}
	return nil
}

func (s *State) commitSend(f Frame, peer string, reviewed Contact) error {
	c := s.Contacts[peer]
	if c.Name != reviewed.Name || c.Mode(f.From) != reviewed.Mode(f.From) {
		return errStale
	}
	if f.Parent != "" {
		p := s.Messages[f.Parent]
		if p.Status != processing || p.Peer != peer || p.Project != f.From {
			return errStale
		}
		s.finish(p)
	}
	return s.Queue(peer, f)
}

func (s *State) Next(project string) Item {
	var next Item
	for _, m := range s.Messages {
		if m.Project != project || m.Status != pending {
			continue
		}
		if next.Status == "" || m.Frame.Expires < next.Frame.Expires || (m.Frame.Expires == next.Frame.Expires && m.Frame.ID < next.Frame.ID) {
			next = m
		}
	}
	return next
}

func (a Session) Inbox(review Review) (Incoming, error) {
	s, err := a.Vault.Load()
	if err != nil {
		return Incoming{}, err
	}
	m := s.Next(a.Project)
	if m.Status == "" {
		return Incoming{Kind: "empty"}, nil
	}
	contact := s.Contacts[m.Peer]
	decision, err := m.reviewRead(contact, review)
	if err != nil {
		return Incoming{}, err
	}

	// Never hold the vault lock while waiting for a person. Revalidate
	// the selected item and approval policy inside the transaction.
	var result Incoming
	err = a.Vault.Update(func(now *State) error {
		current := now.Messages[m.Frame.ID]
		if current.Status != pending || current.Project != a.Project || current.Peer != m.Peer {
			return errStale
		}
		if now.Contacts[m.Peer].Mode(a.Project) != contact.Mode(a.Project) {
			return errStale
		}
		var applyErr error
		result, applyErr = a.applyDecision(now, m, contact, decision)
		return applyErr
	})
	if err != nil {
		if result.SavedFile != "" {
			_ = os.Remove(result.SavedFile)
		}
		return Incoming{}, err
	}
	return result, nil
}

func (f Frame) canRoute() bool { return f.To == "" && f.Kind == "ask" }

func (m Item) reviewRead(c Contact, review Review) (string, error) {
	f := m.Frame
	if f.Kind == "join" {
		return review("Pair with @"+f.From+"? Compare this device fingerprint through a trusted channel first:\n"+m.Peer, false)
	}
	mode := c.Mode(m.Project)
	if f.File == "" && (mode == "auto-read" || mode == "auto") {
		return "yes", nil
	}
	source := "@" + c.Name + "/" + f.From
	prompt := "Share incoming " + f.Kind + " from " + source + " with the model in " + m.Project + "?\n" + f.preview()
	if f.File != "" {
		prompt = "Save the attached file under Received as well?\n" + prompt
	}
	return review(prompt, f.canRoute())
}

func (a Session) applyDecision(s *State, m Item, c Contact, decision string) (Incoming, error) {
	f := m.Frame
	switch decision {
	case "yes":
		return a.accept(s, m, c)
	case "no":
		s.finish(m)
		if f.Kind == "ask" {
			decline := Frame{Kind: "decline", ID: token(), Parent: f.ID, From: a.Project, To: f.From, Text: "Declined", Expires: f.Expires}
			if err := s.Queue(m.Peer, decline); err != nil {
				return Incoming{}, err
			}
		}
		return Incoming{Kind: "declined"}, nil
	}
	project, route := strings.CutPrefix(decision, "route ")
	if !route || !f.canRoute() {
		return Incoming{}, errors.New("review cancelled")
	}
	if !ValidLabel(project) {
		return Incoming{}, errors.New("expected route PROJECT")
	}
	m.Project = project
	s.Messages[f.ID] = m
	return Incoming{Kind: "routed"}, nil
}

func (a Session) accept(s *State, m Item, c Contact) (Incoming, error) {
	f := m.Frame
	if f.Kind == "join" {
		if alias, _ := s.Lookup(f.From); alias != "" || s.Contacts[m.Peer].Name != "" {
			return Incoming{}, errors.New("contact already exists")
		}
		s.Contacts[m.Peer] = Contact{Name: f.From}
		s.finish(m)
		return Incoming{Kind: "paired", From: f.From}, nil
	}
	if s.Contacts[m.Peer].Name != c.Name {
		return Incoming{}, errStale
	}
	saved, err := a.Vault.save(f)
	if err != nil {
		return Incoming{}, err
	}
	result := Incoming{Kind: f.Kind, From: "@" + c.Name + "/" + f.From, ID: f.ID, Text: f.Text, SavedFile: saved}
	if f.Kind == "ask" {
		m.Status = processing
		m.Frame.Data = nil
		s.Messages[f.ID] = m
	} else {
		s.finish(m)
		result.ID = f.Parent
	}
	return result, nil
}
