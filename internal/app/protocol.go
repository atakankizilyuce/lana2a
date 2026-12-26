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
	if !idFormat.MatchString(f.ID) || !ValidLabel(f.From) || (f.To != "" && f.To != project) {
		return errInvalid
	}
	if f.Expires <= now || f.Expires > now+int64(MaxTTL/time.Second)+60 {
		return errInvalid
	}
	if !f.validAttachment() || !f.validPayload(now) {
		return errInvalid
	}
	return nil
}

func (f Frame) validAttachment() bool {
	if f.File == "" {
		return len(f.Data) == 0
	}
	return safeFile(f.File) && len(f.Data) <= maxFile
}

func (f Frame) validPayload(now int64) bool {
	switch f.Kind {
	case "join":
		return f.Text == f.ID && f.Expires <= now+660 && f.Parent == "" && f.File == "" && f.To == ""
	case "ask":
		return f.Parent == "" && validText(f.Text)
	case "reply", "decline":
		if f.Kind == "decline" && (f.Text != "Declined" || f.File != "") {
			return false
		}
		return idFormat.MatchString(f.Parent) && f.To != "" && validText(f.Text)
	default:
		return false
	}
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
		var err error
		result, err = s.receive(peer, a.Project, f)
		return err
	})
	return []byte(result), err
}

func (s *State) receive(peer, project string, f Frame) (string, error) {
	c, known := s.Contacts[peer]
	paired := known && c.Token == ""
	if peer == s.ID() || (f.Kind != "join" && !paired) {
		return "ok", errInvalid
	}
	if prev, exists := s.Messages[f.ID]; exists {
		return prev.replayAck(peer, f, paired)
	}
	result := "ok"
	if f.Kind == "join" {
		if err := s.consumeInvite(f, known); err != nil {
			return result, err
		}
		f.Text = ""
		result = pending
	} else if f.Parent != "" {
		parent := s.Messages[f.Parent]
		if !parent.acceptsReply(peer, f) {
			return result, errInvalid
		}
		s.finish(parent)
	}
	if len(s.Messages) >= 1024 {
		return result, errors.New("queue capacity reached")
	}
	s.Messages[f.ID] = Item{f, peer, project, pending}
	return result, nil
}

func (s *State) consumeInvite(f Frame, known bool) error {
	if known || s.Invite == "" || subtle.ConstantTimeCompare([]byte(f.Text), []byte(s.Invite)) != 1 {
		return errInvalid
	}
	if alias, _ := s.Lookup(f.From); alias != "" {
		return errors.New("alias conflict")
	}
	s.Invite = ""
	return nil
}

// A lost acknowledgement can cause redelivery. Only acknowledge an invitation
// as complete after the recipient has approved the contact.
func (m Item) replayAck(peer string, f Frame, paired bool) (string, error) {
	if m.Status == queued || m.Status == delivered || m.Peer != peer || m.Frame.Kind != f.Kind || m.Frame.Expires != f.Expires {
		return "ok", errInvalid
	}
	if f.Kind == "join" && !(m.Status == done && paired) {
		return pending, nil
	}
	return "ok", nil
}

func (m Item) acceptsReply(peer string, f Frame) bool {
	if m.Status != delivered && m.Status != queued {
		return false
	}
	return m.Peer == peer && m.Frame.Kind == "ask" && m.Project == f.To &&
		(m.Frame.To == "" || m.Frame.To == f.From) && m.Frame.Expires == f.Expires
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
	if err := a.flushInvites(ctx, t, peers, s); err != nil {
		return err
	}
	for key, m := range s.Messages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.Status != queued {
			continue
		}
		if p, ok := routeFor(peers, m.Peer, m.Frame.To); ok {
			if err := a.sendQueued(ctx, t, p, key); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a Session) flushInvites(ctx context.Context, t Transport, peers []lan.Peer, s *State) error {
	for id, c := range s.Contacts {
		if c.Token == "" {
			continue
		}
		if p, ok := routeFor(peers, id, ""); ok {
			if err := a.sendInvite(ctx, t, p, s.Name, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func routeFor(peers []lan.Peer, id, project string) (lan.Peer, bool) {
	for _, p := range peers {
		if p.ID == id && (project == "" || p.Project == project) {
			return p, true
		}
	}
	return lan.Peer{}, false
}

func send(ctx context.Context, t Transport, p lan.Peer, f Frame) bool {
	raw, err := json.Marshal(f)
	if err != nil {
		return false
	}
	ack, err := t.Do(ctx, p, raw)
	return err == nil && string(ack) == "ok"
}

func (a Session) sendInvite(ctx context.Context, t Transport, p lan.Peer, name string, c Contact) error {
	// The random invitation is the stable join id. The receiver erases
	// the secret from the text before offering it for human approval.
	f := Frame{ID: c.Token, Kind: "join", Text: c.Token, From: name, Expires: c.Until}
	if !send(ctx, t, p, f) {
		return nil
	}
	return a.Vault.Update(func(current *State) error {
		if current.Contacts[p.ID].Token == c.Token {
			c.Token = ""
			c.Until = 0
			current.Contacts[p.ID] = c
		}
		return nil
	})
}

func (a Session) sendQueued(ctx context.Context, t Transport, p lan.Peer, key string) error {
	// A revocation may race a slow network request for a previous item.
	latest, err := a.Vault.Load()
	if err != nil {
		return err
	}
	m := latest.Messages[key]
	if m.Status != queued || m.Peer != p.ID || (m.Frame.To != "" && m.Frame.To != p.Project) {
		return nil
	}
	if !send(ctx, t, p, m.Frame) {
		return nil
	}
	return a.Vault.Update(func(current *State) error {
		if current.Messages[key].Status == queued {
			m.Status = delivered
			m.Frame.Text = ""
			m.Frame.Data = nil
			current.Messages[key] = m
		}
		return nil
	})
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
