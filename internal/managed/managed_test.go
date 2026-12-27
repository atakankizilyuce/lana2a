package managed

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gofrs/flock"
)

func requireSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".lana2a", "bin", executableName())
	requireSuccess(t, os.MkdirAll(filepath.Dir(path), 0700))
	requireSuccess(t, stage(path, []byte("original")))
	return home, path
}

func assertBinary(t *testing.T, path string, want []byte) {
	t.Helper()
	_, err := verify(path, nil)
	requireSuccess(t, err)
	got, err := os.ReadFile(path)
	requireSuccess(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("unexpected contents at %s", path)
	}
}

func TestManagedCommand(t *testing.T) {
	const child = "LANA2A_TEST_MANAGED_COMMAND"
	switch os.Getenv(child) {
	case "apply":
		requireSuccess(t, Check())
		requireSuccess(t, Apply([]byte("updated")))
		return
	case "rollback":
		requireSuccess(t, Check())
		requireSuccess(t, Rollback())
		return
	}
	exe, err := os.Executable()
	requireSuccess(t, err)
	data, err := os.ReadFile(exe)
	requireSuccess(t, err)
	for _, name := range []string{"apply", "rollback"} {
		t.Run(name, func(t *testing.T) {
			home, path := fixture(t)
			requireSuccess(t, stage(path, data))
			if name == "rollback" {
				requireSuccess(t, stage(path+previous, []byte("updated")))
			}
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv(child, name)
			cmd := exec.Command(path, "-test.run=^TestManagedCommand$")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("child: %v\n%s", err, out)
			}
			assertBinary(t, path, []byte("updated"))
			assertBinary(t, path+previous, data)
		})
	}
}

func TestRejectUnmanaged(t *testing.T) {
	home, path := fixture(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, err := range []error{Check(), Apply([]byte("new")), Rollback()} {
		if !errors.Is(err, errUnmanaged) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if Apply(nil) == nil || Apply([]byte{}) == nil {
		t.Fatal("accepted an empty update")
	}
	if _, err := locate(".", path); err == nil {
		t.Fatal("accepted relative home")
	}
	if _, err := locate(filepath.Join(home, "unknown"), path); err == nil {
		t.Fatal("accepted absent home")
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if err := Check(); err == nil {
		t.Fatal("accepted missing home")
	}
}

func TestLocateAndUpdate(t *testing.T) {
	home, path := fixture(t)
	located, err := locate(home, path)
	requireSuccess(t, err)
	_, err = verify(located, nil)
	requireSuccess(t, err)
	if err := replace(path, nil, nil); err == nil || !strings.Contains(err.Error(), "no previous") {
		t.Fatalf("rollback without backup: %v", err)
	}
	for _, step := range []struct{ binary, active, backup string }{
		{"second", "second", "original"},
		{"third", "third", "second"},
		{"third", "third", "second"},
		{"", "second", "third"},
		{"", "third", "second"},
	} {
		var binary []byte
		if step.binary != "" {
			binary = []byte(step.binary)
		}
		requireSuccess(t, replace(path, binary, nil))
		assertBinary(t, path, []byte(step.active))
		assertBinary(t, path+previous, []byte(step.backup))
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	requireSuccess(t, err)
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("unexpected staging directory %s", entry.Name())
		}
	}
}

func TestRejectUnsafeInstallationDirectory(t *testing.T) {
	home, path := fixture(t)
	dir := filepath.Dir(path)
	requireSuccess(t, os.Rename(dir, dir+"-moved"))
	if _, err := locate(home, path); err == nil {
		t.Fatal("accepted missing directory")
	}
	if runtime.GOOS == "windows" {
		return
	}
	requireSuccess(t, os.Symlink(dir+"-moved", dir))
	if _, err := locate(home, path); err == nil {
		t.Fatal("accepted linked bin directory")
	}
	requireSuccess(t, os.Chmod(filepath.Dir(dir), 0777))
	if _, err := inspect(filepath.Dir(dir), os.ModeDir); err == nil {
		t.Fatal("accepted world-writable directory")
	}
}

func TestRejectCorruption(t *testing.T) {
	for _, tc := range []struct{ suffix, content string }{
		{"", "altered"}, {"", ""}, {marker, "short"}, {marker, strings.Repeat("0", 64)},
		{previous, "orphan"}, {previous + marker, "orphan"},
	} {
		t.Run(tc.suffix+tc.content, func(t *testing.T) {
			_, path := fixture(t)
			suspect := path + tc.suffix
			requireSuccess(t, os.WriteFile(suspect, []byte(tc.content), 0700))
			for _, binary := range [][]byte{nil, []byte("new")} {
				if err := replace(path, binary, nil); err == nil {
					t.Fatal("accepted invalid installation")
				}
				got, err := os.ReadFile(suspect)
				requireSuccess(t, err)
				if string(got) != tc.content {
					t.Fatal("modified unrecognized file")
				}
			}
		})
	}
}

func TestRejectUnsafePaths(t *testing.T) {
	for _, suffix := range []string{"", marker, previous, previous + marker, ".update.lock"} {
		t.Run(suffix, func(t *testing.T) {
			_, path := fixture(t)
			requireSuccess(t, stage(path+previous, []byte("backup")))
			target := path + suffix
			if suffix == ".update.lock" {
				requireSuccess(t, os.WriteFile(target, nil, 0600))
			}
			requireSuccess(t, os.Rename(target, target+"-moved"))
			if runtime.GOOS == "windows" {
				requireSuccess(t, os.Mkdir(target, 0700))
			} else {
				requireSuccess(t, os.Symlink(target+"-moved", target))
			}
			if err := replace(path, []byte("new"), nil); err == nil {
				t.Fatal("accepted unsafe file")
			}
		})
	}
}

func TestConcurrentUpdate(t *testing.T) {
	_, path := fixture(t)
	lock := flock.New(path + ".update.lock")
	requireSuccess(t, lock.Lock())
	defer lock.Close()
	if err := replace(path, []byte("updated"), nil); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("concurrent update: %v", err)
	}
	assertBinary(t, path, []byte("original"))
}

func TestRecoverAfterFailedRename(t *testing.T) {
	for _, windows := range []bool{false, true} {
		for _, binary := range [][]byte{nil, []byte("next")} {
			t.Run(fmt.Sprintf("windows=%t/rollback=%t", windows, binary == nil), func(t *testing.T) {
				_, path := fixture(t)
				requireSuccess(t, stage(path+previous, []byte("backup")))
				dir, err := os.MkdirTemp(filepath.Dir(path), "staging")
				requireSuccess(t, err)
				steps, err := prepare(path, dir, binary, true, windows)
				requireSuccess(t, err)
				assertRecoveryAtEachStep(t, path, steps)
			})
		}
	}
}

func assertRecoveryAtEachStep(t *testing.T, path string, steps []move) {
	t.Helper()
	for index := range steps {
		calls := 0
		err := commit(steps, func(from, to string) error {
			calls++
			if calls == index+1 {
				return os.ErrPermission
			}
			return os.Rename(from, to)
		})
		if !errors.Is(err, os.ErrPermission) || errors.Is(err, errRecovery) {
			t.Fatalf("step %d: %v", index, err)
		}
		assertBinary(t, path, []byte("original"))
		assertBinary(t, path+previous, []byte("backup"))
	}
}

func TestRecoveryFailure(t *testing.T) {
	calls := 0
	err := commit([]move{{"a", "b"}, {"c", "d"}}, func(from, to string) error {
		calls++
		if calls == 1 {
			return nil
		}
		return os.ErrPermission
	})
	if !errors.Is(err, errRecovery) {
		t.Fatalf("missing recovery warning: %v", err)
	}
}

func TestStagingErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if err := install(filepath.Join(missing, "lana2a"), nil, false); err == nil {
		t.Fatal("created staging directory without installation")
	}
	if _, err := prepare(missing, missing, []byte("new"), false, false); err == nil {
		t.Fatal("staged in absent directory")
	}
	if _, err := prepare(missing, dir, nil, true, false); err == nil {
		t.Fatal("linked absent executable")
	}
}

func TestRejectStaleImage(t *testing.T) {
	_, path := fixture(t)
	image, err := identity(path)
	requireSuccess(t, err)
	requireSuccess(t, replace(path, []byte("new"), image))
	if err := replace(path, []byte("stale"), image); err == nil {
		t.Fatal("accepted a stale updater")
	}
	assertBinary(t, path, []byte("new"))
	assertBinary(t, path+previous, []byte("original"))
}

func TestRunningImage(t *testing.T) {
	exe, err := os.Executable()
	requireSuccess(t, err)
	info, err := os.Stat(exe)
	requireSuccess(t, err)
	image, err := runningImage()
	requireSuccess(t, err)
	if !os.SameFile(info, image) {
		t.Fatal("running image does not match the test executable")
	}
	if _, err := identity(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("captured identity of a missing file")
	}
}
