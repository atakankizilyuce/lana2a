package managed

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type move struct {
	from, to string
}

var errRecovery = errors.New("could not restore every original file")

func install(path string, binary []byte, hasBackup bool) error {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".update-")
	if err != nil {
		return err
	}
	steps, err := prepare(path, dir, binary, hasBackup, runtime.GOOS == "windows")
	if err == nil {
		err = commit(steps, os.Rename)
	}
	if errors.Is(err, errRecovery) {
		return fmt.Errorf("%w; recovery files retained in %s", err, dir)
	}
	if cleanup := os.RemoveAll(dir); cleanup != nil {
		return errors.Join(err, fmt.Errorf("could not remove update directory: %w", cleanup))
	}
	return err
}

func prepare(path, dir string, binary []byte, hasBackup, windows bool) ([]move, error) {
	old := filepath.Join(dir, "old")
	next := old
	if binary != nil {
		next = filepath.Join(dir, "new")
		if err := stage(next, binary); err != nil {
			return nil, err
		}
	}
	// POSIX can replace an executing binary in one final rename. Keep its
	// inode linked for rollback. Windows must move the running image first.
	running := path
	if !windows {
		running = filepath.Join(dir, "running")
		if err := os.Link(path, running); err != nil {
			return nil, err
		}
	}
	var steps []move
	backup := path + previous
	if hasBackup {
		steps = append(steps, move{backup, old}, move{backup + marker, old + marker})
	}
	return append(steps,
		move{path + marker, backup + marker},
		move{next + marker, path + marker},
		move{running, backup},
		move{next, path},
	), nil
}

func stage(path string, binary []byte) error {
	if err := os.WriteFile(path, binary, 0700); err != nil {
		return err
	}
	return os.WriteFile(path+marker, []byte(checksum(binary)), 0600)
}

func checksum(binary []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(binary))
}

// No move overwrites an original until the last step. Undo in reverse order
// on a failed rename, keeping the staging directory if recovery also fails.
func commit(steps []move, rename func(string, string) error) error {
	for i, step := range steps {
		if err := rename(step.from, step.to); err != nil {
			return errors.Join(fmt.Errorf("close LANA2A clients and retry the update: %w", err), undo(steps[:i], rename))
		}
	}
	return nil
}

func undo(steps []move, rename func(string, string) error) error {
	for i := len(steps) - 1; i >= 0; i-- {
		step := steps[i]
		if err := rename(step.to, step.from); err != nil {
			return errors.Join(errRecovery, err)
		}
	}
	return nil
}
