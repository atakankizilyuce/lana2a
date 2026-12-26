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
	f := Frame{ID: token(), From: a.Project, Kind: "ask", Text: text, File: file, Data: data, Expires: time.Now().Add(s.TTL).Unix()}
	var peer string
	if parent != "" {
		m := s.Messages[parent]
		if m.Project != a.Project || m.Status != processing || m.Frame.Kind != "ask" {
			return "", errStale
		}
		f.Kind = "reply"
		f.Parent = parent
		f.To = m.Frame.From
		f.Expires = m.Frame.Expires
		peer = m.Peer
	} else {
		peer, f.To, err = s.resolve(target)
		if err != nil {
			return "", err
		}
	}
	contact := s.Contacts[peer]
	mode := contact.Mode(a.Project)
	auto := parent != "" && (mode == "auto-reply" || mode == "auto") && file == ""
	if !auto {
		dest := "@" + contact.Name
		if f.To != "" {
			dest += "/" + f.To
		}
		decision, err := review("Send "+f.Kind+" to "+dest+" from "+a.Project+"?\n"+f.preview(), false)
		if err != nil {
			return "", err
		}
		if decision != "yes" {
			return "", errors.New("send cancelled")
		}
	}
	err = a.Vault.Update(func(now *State) error {
		c := now.Contacts[peer]
		if c.Name != contact.Name || c.Mode(a.Project) != mode {
			return errStale
		}
		if parent != "" {
			p := now.Messages[parent]
			if p.Status != processing || p.Peer != peer || p.Project != a.Project {
				return errStale
			}
			now.finish(p)
		}
		return now.Queue(peer, f)
	})
	if err != nil {
		return "", err
	}
	return f.ID, nil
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
	var result Incoming
	s, err := a.Vault.Load()
	if err != nil {
		return result, err
	}
	m := s.Next(a.Project)
	if m.Status == "" {
		return Incoming{Kind: "empty"}, nil
	}
	f := m.Frame
	c := s.Contacts[m.Peer]
	mode := c.Mode(a.Project)
	route := f.To == "" && f.Kind == "ask"
	source := "@" + c.Name + "/" + f.From
	prompt := "Share incoming " + f.Kind + " from " + source + " with the model in " + a.Project + "?\n" + f.preview()
	if f.File != "" {
		prompt = "Save the attached file under Received as well?\n" + prompt
	}
	if f.Kind == "join" {
		prompt = "Pair with @" + f.From + "? Compare this device fingerprint through a trusted channel first:\n" + m.Peer
	}
	decision := "yes"
	if f.Kind == "join" || f.File != "" || (mode != "auto-read" && mode != "auto") {
		decision, err = review(prompt, route)
		if err != nil {
			return result, err
		}
	}
	var saved string
	err = a.Vault.Update(func(now *State) error {
		current := now.Messages[f.ID]
		if current.Status != pending || current.Project != a.Project || current.Peer != m.Peer || now.Contacts[m.Peer].Mode(a.Project) != mode {
			return errStale
		}
		if route && strings.HasPrefix(decision, "route ") {
			project := strings.TrimPrefix(decision, "route ")
			if !ValidLabel(project) {
				return errors.New("expected route PROJECT")
			}
			current.Project = project
			now.Messages[f.ID] = current
			result.Kind = "routed"
			return nil
		}
		if decision != "yes" && decision != "no" {
			return errors.New("review cancelled")
		}
		if decision == "no" {
			now.finish(m)
			result.Kind = "declined"
			if f.Kind == "ask" {
				return now.Queue(m.Peer, Frame{Kind: "decline", ID: token(), Parent: f.ID, From: a.Project, To: f.From, Text: "Declined", Expires: f.Expires})
			}
			return nil
		}
		if f.Kind == "join" {
			if alias, _ := now.Lookup(f.From); alias != "" || now.Contacts[m.Peer].Name != "" {
				return errors.New("contact already exists")
			}
			now.Contacts[m.Peer] = Contact{Name: f.From}
			now.finish(m)
			result = Incoming{Kind: "paired", From: f.From}
			return nil
		}
		if now.Contacts[m.Peer].Name != c.Name {
			return errStale
		}
		saved, err = a.Vault.save(f)
		if err != nil {
			return err
		}
		result = Incoming{Kind: f.Kind, From: source, ID: f.ID, Text: f.Text, SavedFile: saved}
		if f.Kind == "ask" {
			m.Status = processing
			m.Frame.Data = nil
			now.Messages[f.ID] = m
		} else {
			now.finish(m)
			result.ID = f.Parent
		}
		return nil
	})
	if err != nil {
		if saved != "" {
			_ = os.Remove(saved)
		}
		return Incoming{}, err
	}
	return result, nil
}
