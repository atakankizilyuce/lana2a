package app

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/json"
	"errors"

	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/atakankizilyuce/lana2a/internal/lan"
)

const (
	MaxTTL     = 30 * 24 * time.Hour
	maxFile    = 1 << 20
	maxText    = 4096
	queued     = "queued"
	pending    = "pending"
	processing = "processing"
	delivered  = "delivered"
	done       = "done"
)

var (
	errInvalid = errors.New("invalid request")
	errStale   = errors.New("item expired or already handled")
	idFormat   = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)
	pinFormat  = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type Frame struct {
	Kind     string
	ID       string
	Parent   string
	From, To string
	Text     string
	File     string
	Data     []byte
	Expires  int64
}
type Item struct {
	Frame                 Frame
	Peer, Project, Status string
}
type Transport interface {
	Peers() []lan.Peer
	Do(context.Context, lan.Peer, []byte) ([]byte, error)
}
type Session struct {
	Vault   *Vault
	Project string
}

func (s *State) ID() string { return lan.ID(s.Key.Public().(ed25519.PublicKey)) }
func (s *State) Lookup(alias string) (string, Contact) {
	for id, c := range s.Contacts {
		if c.Name == alias {
			return id, c
		}
	}
	return "", Contact{}
}
func (s *State) InviteLink() string {
	s.Invite = token()
	s.InviteUntil = time.Now().Add(10 * time.Minute).Unix()
	return "lana2a://invite/" + s.ID() + "/" + s.Invite
}
func (s *State) Pair(alias, link string) error {
	parts := strings.Split(strings.TrimPrefix(link, "lana2a://invite/"), "/")
	if len(parts) != 2 || !pinFormat.MatchString(parts[0]) || !idFormat.MatchString(parts[1]) || !ValidLabel(alias) {
		return errInvalid
	}
	id := parts[0]
	if existing, _ := s.Lookup(alias); existing != "" || s.Contacts[id].Name != "" || id == s.ID() {
		return errors.New("already paired, pending, self or duplicate alias")
	}
	s.Contacts[id] = Contact{Name: alias, Token: parts[1], Until: time.Now().Add(10 * time.Minute).Unix()}
	return nil
}
func (s *State) Forget(alias string) error {
	id, _ := s.Lookup(alias)
	if id == "" {
		return errors.New("unknown contact")
	}
	delete(s.Contacts, id)
	for k, m := range s.Messages {
		if m.Peer == id {
			delete(s.Messages, k)
		}
	}
	return nil
}
func (c Contact) Mode(project string) string {
	if mode := c.Policy[project]; mode != "" {
		return mode
	}
	return c.Policy["*"]
}
func (s *State) Policy(alias, project, mode string) error {
	id, c := s.Lookup(alias)
	if id == "" || c.Token != "" || (!ValidLabel(project) && project != "*") {
		return errInvalid
	}
	switch mode {
	case "manual", "auto-read", "auto-reply", "auto":
	default:
		return errInvalid
	}
	if c.Policy == nil {
		c.Policy = map[string]string{}
	}
	c.Policy[project] = mode
	s.Contacts[id] = c
	return nil
}
func safeFile(name string) bool {
	return ValidLabel(name) && !strings.HasPrefix(name, ".") && !strings.HasSuffix(name, ".")
}
func validText(text string) bool {
	if strings.TrimSpace(text) == "" || len(text) > maxText || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if (unicode.IsControl(r) && r != '\n' && r != '\t') || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}
func (f Frame) validate(project string, now int64) error {
	if !idFormat.MatchString(f.ID) || !ValidLabel(f.From) || (f.To != "" && f.To != project) || f.Expires <= now || f.Expires > now+int64(MaxTTL/time.Second)+60 {
		return errInvalid
	}
	if (f.File == "" && len(f.Data) > 0) || (f.File != "" && (!safeFile(f.File) || len(f.Data) > maxFile)) {
		return errInvalid
	}
	switch f.Kind {
	case "join":
		if f.Text != f.ID || f.Expires > now+660 || f.Parent != "" || f.File != "" || f.To != "" {
			return errInvalid
		}
	case "ask":
		if f.Parent != "" || !validText(f.Text) {
			return errInvalid
		}
	case "reply", "decline":
		if !idFormat.MatchString(f.Parent) || f.To == "" || !validText(f.Text) {
			return errInvalid
		}
		if f.Kind == "decline" && (f.Text != "Declined" || f.File != "") {
			return errInvalid
		}
	default:
		return errInvalid
	}
	return nil
}

// Receive is invoked only after mutual TLS. Peer identity always comes from
// the verified public key, never from a name or identifier inside a frame.
func (a Session) Receive(peer string, data []byte) ([]byte, error) {
	var f Frame
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, errInvalid
	}
	if err := f.validate(a.Project, time.Now().Unix()); err != nil {
		return nil, err
	}
	result := "ok"
	err := a.Vault.Update(func(s *State) error {
		if peer == s.ID() {
			return errInvalid
		}
		c, known := s.Contacts[peer]

		if f.Kind != "join" && (!known || c.Token != "") {
			return errInvalid
		}
		if prev, exists := s.Messages[f.ID]; exists {
			if prev.Status == queued || prev.Status == delivered || prev.Peer != peer || prev.Frame.Kind != f.Kind || prev.Frame.Expires != f.Expires {
				return errInvalid
			}
			if f.Kind == "join" && !(prev.Status == done && known && c.Token == "") {
				result = "pending"
			}
			return nil
		}
		if f.Kind == "join" {
			if known || s.Invite == "" || subtle.ConstantTimeCompare([]byte(f.Text), []byte(s.Invite)) != 1 {
				return errInvalid
			}
			if alias, _ := s.Lookup(f.From); alias != "" {
				return errors.New("alias conflict")
			}
			s.Invite = ""
			f.Text = ""
			result = "pending"
		} else if f.Parent != "" {
			parent, ok := s.Messages[f.Parent]
			if !ok || parent.Peer != peer || parent.Frame.Kind != "ask" || (parent.Status != delivered && parent.Status != queued) || parent.Project != f.To || (parent.Frame.To != "" && parent.Frame.To != f.From) || f.Expires != parent.Frame.Expires {
				return errInvalid
			}
			s.finish(parent)
		}
		if len(s.Messages) >= 1024 {
			return errors.New("queue capacity reached")
		}
		s.Messages[f.ID] = Item{f, peer, a.Project, pending}
		return nil
	})
	return []byte(result), err
}
func (s *State) finish(m Item) {
	m.Frame.Text = ""
	m.Frame.Data = nil
	m.Status = done
	s.Messages[m.Frame.ID] = m
}
func (s *State) resolve(target string) (string, string, error) {
	name, project, directed := strings.Cut(strings.TrimPrefix(target, "@"), "/")
	id, c := s.Lookup(name)
	if id == "" || c.Token != "" || (directed && !ValidLabel(project)) {
		return "", "", errors.New("expected a paired @name or @name/project")
	}
	return id, project, nil
}

// Flush runs from each CLI process. Stable IDs make retries safe across lost
// acknowledgments and concurrent sessions sharing one profile.
func (a Session) Flush(ctx context.Context, t Transport) error {
	s, err := a.Vault.Load()
	if err != nil {
		return err
	}
	peers := t.Peers()
	send := func(id string, f Frame) bool {
		for _, p := range peers {
			if p.ID != id || (f.To != "" && p.Project != f.To) {
				continue
			}
			raw, _ := json.Marshal(f)
			ack, err := t.Do(ctx, p, raw)
			return err == nil && string(ack) == "ok"
		}
		return false
	}
	for id, c := range s.Contacts {
		if c.Token == "" {
			continue
		}
		// The random invitation is the stable join id. The receiver erases
		// the secret from the text before offering it for human approval.
		f := Frame{ID: c.Token, Kind: "join", Text: c.Token, From: s.Name, Expires: c.Until}
		if send(id, f) {
			err = a.Vault.Update(func(current *State) error {
				if current.Contacts[id].Token == c.Token {
					c.Token = ""
					c.Until = 0
					current.Contacts[id] = c
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	for key, m := range s.Messages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if m.Status != queued || !hasRoute(peers, m) {
			continue
		}
		// A revocation may race a slow network request for a previous item.
		latest, err := a.Vault.Load()
		if err != nil {
			return err
		}
		if latest.Messages[key].Status != queued {
			continue
		}
		if send(m.Peer, m.Frame) {
			err = a.Vault.Update(func(current *State) error {
				if current.Messages[key].Status == queued {
					m.Status = delivered
					m.Frame.Text = ""
					m.Frame.Data = nil
					current.Messages[key] = m
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *State) Queue(peer string, f Frame) error {
	if c, ok := s.Contacts[peer]; !ok || c.Token != "" {
		return errInvalid
	}
	if err := f.validate(f.To, time.Now().Unix()); err != nil {
		return err
	}
	if len(s.Messages) >= 1024 {
		return errors.New("queue capacity reached")
	}
	s.Messages[f.ID] = Item{f, peer, f.From, queued}
	return nil
}

func hasRoute(peers []lan.Peer, m Item) bool {
	for _, p := range peers {
		if p.ID == m.Peer && (m.Frame.To == "" || m.Frame.To == p.Project) {
			return true
		}
	}
	return false
}
