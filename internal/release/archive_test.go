package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

type member struct{ name, body string }

func fixture(t *testing.T, windows bool, entries ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	if windows {
		w := zip.NewWriter(&buf)
		for _, e := range entries {
			f, err := w.Create(e.name)
			check(t, err)
			_, err = f.Write([]byte(e.body))
			check(t, err)
		}
		check(t, w.Close())
	} else {
		z := gzip.NewWriter(&buf)
		w := tar.NewWriter(z)
		for _, e := range entries {
			check(t, w.WriteHeader(&tar.Header{Name: e.name, Size: int64(len(e.body)), Mode: 0755}))
			_, err := w.Write([]byte(e.body))
			check(t, err)
		}
		check(t, w.Close())
		check(t, z.Close())
	}
	return buf.Bytes()
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestUnpack(t *testing.T) {
	for _, windows := range []bool{true, false} {
		name := "lana2a"
		if windows {
			name += ".exe"
		}
		binary := member{name, "program"}
		v := member{"VERSION", "1.2.3\n"}
		archive := fixture(t, windows, binary, v, member{"docs/install.md", "guide"})
		got, err := unpack(archive, testTag, windows)
		if err != nil || string(got) != "program" {
			t.Errorf("unpack = %q, %v", got, err)
		}
		checkInvalidMembers(t, windows, binary, v)
		if _, err := unpack(archive[:10], testTag, windows); err == nil {
			t.Error("accepted truncated archive")
		}
		archive[len(archive)-1] ^= 1
		if _, err := unpack(archive, testTag, windows); !windows && err == nil {
			t.Error("accepted corrupt gzip trailer")
		}
	}
}

func TestRejectLinks(t *testing.T) {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	check(t, w.WriteHeader(&tar.Header{Name: "lana2a", Typeflag: tar.TypeSymlink, Linkname: "README.md"}))
	check(t, w.Close())
	check(t, z.Close())
	if _, err := unpack(buf.Bytes(), testTag, false); err == nil {
		t.Fatal("accepted tar symlink")
	}
	if _, err := unpack(fixture(t, true, member{"docs/", ""}), testTag, true); err == nil {
		t.Fatal("accepted zip directory")
	}
}

func checkInvalidMembers(t *testing.T, windows bool, binary, v member) {
	t.Helper()
	for _, entries := range [][]member{
		{v}, {binary}, {binary, binary, v}, {binary, v, v}, {binary, {"VERSION", "1.2.4"}},
		{binary, {"VERSION", strings.Repeat(" ", 129) + "1.2.3"}},
		{binary, v, {"../outside", "file"}}, {binary, v, {"C:\\app", "file"}},
		{{binary.name, ""}, v}, {{"path/" + binary.name, "file"}, v},
	} {
		if data, err := unpack(fixture(t, windows, entries...), testTag, windows); err == nil || data != nil {
			t.Errorf("accepted %v", entries)
		}
	}
}
