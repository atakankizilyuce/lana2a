// Package app implements LANA2A's local profile and message lifecycle.
package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gofrs/flock"
	"github.com/zalando/go-keyring"
)

const (
	maxState      = 32 << 20
	vaultFilename = "state.vault"
)

var label = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

func ValidLabel(s string) bool { return label.MatchString(s) && s != "." && s != ".." }
func token() string            { return rand.Text() }

type Contact struct {
	Name string
	// A nonempty token denotes an unconfirmed outbound invitation.
	Token  string
	Until  int64
	Policy map[string]string
}
type State struct {
	Name, Interface string
	TTL             time.Duration
	Key             ed25519.PrivateKey
	Contacts        map[string]Contact // certificate fingerprint -> local alias
	Projects        map[string]string
	Messages        map[string]Item
	Invite          string
	InviteUntil     int64
}
type Vault struct {
	dir    string
	cipher cipher.AEAD
}

func Dir() (string, error) {
	home, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "lana2a"), nil
}
func ensureDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a private directory")
	}
	return nil
}
func newVault(dir string, key []byte) (*Vault, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Vault{dir, a}, nil
}

// Open requires the OS secret store. Never silently replace an inaccessible key.
func Open() (*Vault, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	raw, err := keyring.Get("lana2a", "profile-v1")
	if err != nil {
		return nil, fmt.Errorf("unlock the OS keyring or run lana2a init: %w", err)
	}
	key, err := hex.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	return newVault(dir, key)
}
func Init(name, iface string) error {
	if !ValidLabel(name) || iface == "" {
		return errors.New("choose a name (1-40 letters, digits, dot, dash, underscore) and a private LAN interface")
	}
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err = ensureDir(dir); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(dir, "state.lock"))
	if err = lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	if _, err = os.Lstat(filepath.Join(dir, vaultFilename)); !os.IsNotExist(err) {
		return errors.New("profile already exists or is inaccessible")
	}
	for _, sub := range []string{"Share", "Received"} {
		if err = ensureDir(filepath.Join(dir, sub)); err != nil {
			return err
		}
	}
	v, err := Open()
	if errors.Is(err, keyring.ErrNotFound) {
		key := make([]byte, 32)
		rand.Read(key)
		if err = keyring.Set("lana2a", "profile-v1", hex.EncodeToString(key)); err != nil {
			return err
		}
		v, err = Open()
	}
	if err != nil {
		return err
	}
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	return v.write(&State{Name: name, Interface: iface, TTL: 24 * time.Hour, Key: key, Contacts: map[string]Contact{}, Messages: map[string]Item{}})
}
func (v *Vault) write(s *State) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if len(raw) > maxState {
		return errors.New("local queue full")
	}
	sealed := v.cipher.Seal(nil, nil, raw, []byte("lana2a/v1"))
	f, err := os.CreateTemp(v.dir, "*.vault")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(sealed)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(v.dir, vaultFilename))
}
func (v *Vault) Load() (*State, error)                { return v.transaction(nil) }
func (v *Vault) Update(edit func(*State) error) error { _, err := v.transaction(edit); return err }
func (v *Vault) transaction(edit func(*State) error) (*State, error) {
	lock := flock.New(filepath.Join(v.dir, "state.lock"))
	if err := lock.Lock(); err != nil {
		return nil, err
	}
	defer lock.Unlock()
	data, err := os.ReadFile(filepath.Join(v.dir, vaultFilename))
	if err != nil {
		return nil, err
	}
	raw, err := v.cipher.Open(nil, nil, data, []byte("lana2a/v1"))
	if err != nil {
		return nil, fmt.Errorf("cannot authenticate local state: %w", err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if len(s.Key) != ed25519.PrivateKeySize || s.Messages == nil || s.Contacts == nil {
		return nil, errors.New("invalid local profile")
	}
	dirty := s.prune(time.Now().Unix())
	if edit != nil {
		if err = edit(&s); err != nil {
			return nil, err
		}
		dirty = true
	}
	if dirty {
		err = v.write(&s)
	}
	return &s, err
}
func (s *State) prune(now int64) bool {
	dirty := false
	if s.Invite != "" && s.InviteUntil <= now {
		s.Invite = ""
		dirty = true
	}
	for id, c := range s.Contacts {
		if c.Token != "" && c.Until <= now {
			delete(s.Contacts, id)
			dirty = true
		}
	}
	for id, m := range s.Messages {
		if m.Frame.Expires <= now {
			delete(s.Messages, id)
			dirty = true
		}
	}
	return dirty
}

// Claim reserves a distinct, human-readable address for each live CLI.
func (v *Vault) Claim(base string) (string, func(), error) {
	if !ValidLabel(base) {
		return "", nil, errors.New("invalid project alias")
	}
	for i := 1; i <= 99; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%.37s-%d", base, i)
		}
		lock := flock.New(filepath.Join(v.dir, "session-"+name+".lock"))
		ok, err := lock.TryLock()
		if err != nil {
			return "", nil, err
		}
		if ok {
			return name, func() { _ = lock.Unlock() }, nil
		}
	}
	return "", nil, errors.New("too many sessions")
}
