// Package managed replaces the private executable installed by the npm bootstrap.
package managed

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/gofrs/flock"
)

const (
	marker   = ".sha256"
	previous = ".previous"
)

var errUnmanaged = errors.New("run the LANA2A executable installed by the npm bootstrap to update or roll back")

// Check verifies that the running command belongs to a managed installation.
func Check() error {
	path, image, err := current()
	if err != nil {
		return err
	}
	_, err = verify(path, image)
	return err
}

// Apply installs an executable already verified by the release downloader.
func Apply(binary []byte) error {
	if len(binary) == 0 {
		return errors.New("empty replacement executable")
	}
	return change(binary)
}

// Rollback swaps the active and previous executables without downloading anything.
func Rollback() error {
	return change(nil)
}

// Capture the image identity before downloading. A second updater may finish
// between Check and Apply, even if both obtain the installation lock.
var runningImage = sync.OnceValues(func() (os.FileInfo, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if runtime.GOOS == "linux" {
		exe = "/proc/self/exe"
	}
	return identity(exe)
})

func identity(exe string) (os.FileInfo, error) {
	file, err := os.Open(exe)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.Stat()
}

func current() (string, os.FileInfo, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", nil, err
	}
	path, err := locate(home, exe)
	if err != nil {
		return "", nil, err
	}
	image, err := runningImage()
	return path, image, err
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "lana2a.exe"
	}
	return "lana2a"
}

func locate(home, exe string) (string, error) {
	if !filepath.IsAbs(home) {
		return "", errUnmanaged
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	base := filepath.Join(resolved, ".lana2a")
	dir := filepath.Join(base, "bin")
	path := filepath.Join(dir, executableName())
	if !samePath(exe, path) && !samePath(exe, filepath.Join(home, ".lana2a", "bin", executableName())) {
		return "", errUnmanaged
	}
	for _, d := range []string{base, dir} {
		if _, err := inspect(d, os.ModeDir); err != nil {
			return "", err
		}
	}
	return path, nil
}

func samePath(a, b string) bool {
	return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b))
}

func inspect(path string, kind os.FileMode) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().Type() != kind || !safePermissions(info) {
		return nil, fmt.Errorf("unsafe installation path: %s", path)
	}
	return info, nil
}

func verify(path string, image os.FileInfo) (string, error) {
	info, err := inspect(path, 0)
	if err != nil {
		return "", err
	}
	if info.Size() == 0 || (runtime.GOOS != "windows" && info.Mode().Perm()&0100 == 0) {
		return "", fmt.Errorf("invalid executable: %s", path)
	}
	if image != nil && !os.SameFile(info, image) {
		return "", errors.New("the installed executable changed, restart LANA2A and retry")
	}
	return verifyChecksum(path)
}

func verifyChecksum(path string) (string, error) {
	record, err := inspect(path+marker, 0)
	if err != nil {
		return "", err
	}
	if record.Size() != sha256.Size*2 {
		return "", fmt.Errorf("invalid checksum file for %s", path)
	}
	expected, err := os.ReadFile(path + marker)
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != string(expected) {
		return "", fmt.Errorf("local checksum mismatch for %s", path)
	}
	return string(expected), nil
}

func change(binary []byte) error {
	path, image, err := current()
	if err != nil {
		return err
	}
	return replace(path, binary, image)
}

func replace(path string, binary []byte, image os.FileInfo) error {
	name := path + ".update.lock"
	if _, err := inspect(name, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lock := flock.New(name)
	held, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !held {
		return errors.New("another LANA2A update is in progress")
	}
	defer lock.Close()
	digest, err := verify(path, image)
	if err != nil {
		return err
	}
	if binary != nil && digest == checksum(binary) {
		return nil
	}
	backup := path + previous
	exists := !missing(backup) || !missing(backup+marker)
	if exists {
		if _, err := verify(backup, nil); err != nil {
			return err
		}
	} else if binary == nil {
		return errors.New("no previous LANA2A executable to restore")
	}
	return install(path, binary, exists)
}

func missing(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}
