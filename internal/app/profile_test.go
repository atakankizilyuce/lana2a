package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func isolatedProfile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	dir, err := Dir()
	check(t, err)
	return dir
}

func TestMissingConfigHome(t *testing.T) {
	isolatedProfile(t)
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	if _, err := Open(); err == nil {
		t.Fatal("opened a profile without a config root")
	}
	if err := Init("alice", "test"); err == nil {
		t.Fatal("initialized an unscoped profile")
	}
}

func TestInitPreservesUnusableKeyringEntry(t *testing.T) {
	dir := isolatedProfile(t)
	if err := Init("invalid alias", "test"); err == nil {
		t.Fatal("invalid alias accepted")
	}
	for _, invalid := range []string{"invalid", "ab"} {
		check(t, keyring.Set("lana2a", "profile-v1", invalid))
		if err := Init("alice", "test"); err == nil {
			t.Fatal("accepted invalid keyring entry")
		}
		value, err := keyring.Get("lana2a", "profile-v1")
		check(t, err)
		if value != invalid {
			t.Fatal("keyring entry was replaced")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, vaultFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected profile after failed init")
	}
}

func blockLockPath(t *testing.T, path string) {
	t.Helper()
	// macOS permits locks on directories. A self-referencing link fails to open on Unix.
	if runtime.GOOS == "windows" {
		check(t, os.Mkdir(path, 0700))
		return
	}
	check(t, os.Symlink(filepath.Base(path), path))
}

func TestProfileLayoutConflict(t *testing.T) {
	for _, name := range []string{".", "Share", "Received", "state.lock"} {
		t.Run(name, func(t *testing.T) {
			dir := isolatedProfile(t)
			path := filepath.Join(dir, name)
			check(t, os.MkdirAll(filepath.Dir(path), 0700))
			if name == "state.lock" {
				blockLockPath(t, path)
			} else {
				check(t, os.WriteFile(path, []byte("existing"), 0600))
			}
			if err := Init("alice", "test"); err == nil {
				t.Fatal("initialized over an incompatible path")
			}
			if _, err := os.Lstat(path); err != nil {
				t.Fatal("conflicting path removed", err)
			}
		})
	}
}

func TestUnavailableVaultPreventsDelivery(t *testing.T) {
	a, b := paired(t)
	link := connect(t, a, b)
	check(t, os.Remove(filepath.Join(a.Vault.dir, vaultFilename)))
	if _, err := a.Inbox(unexpectedForm(t)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing vault treated as empty inbox")
	}
	if _, err := a.Send("@bob", "", "Hello", "", unexpectedForm(t)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("draft accepted without vault")
	}
	if err := a.Flush(t.Context(), link); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("flush succeeded without vault")
	}
}

func TestIncompleteProfileRejected(t *testing.T) {
	a := session(t, "alice", "api")
	s := load(t, a)
	s.Contacts = nil
	check(t, a.Vault.write(s))
	if _, err := a.Vault.Load(); err == nil {
		t.Fatal("incomplete profile accepted")
	}
}

func TestSessionAndVaultLocksMustBeUsable(t *testing.T) {
	a := session(t, "alice", "api")
	if _, _, err := a.Vault.Claim("bad label"); err == nil {
		t.Fatal("reserved an invalid alias")
	}
	blockLockPath(t, filepath.Join(a.Vault.dir, "session-api.lock"))
	if _, _, err := a.Vault.Claim("api"); err == nil {
		t.Fatal("ignored unreadable session lock")
	}
	blockLockPath(t, filepath.Join(a.Vault.dir, "state.lock"))
	if _, err := a.Vault.Load(); err == nil {
		t.Fatal("read a vault without a usable lock")
	}
}
