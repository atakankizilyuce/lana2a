package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"strings"
)

const maxMembers = 128

var invalidArchive = errors.New("invalid LANA2A release archive")

type contents struct {
	seen            map[string]bool
	target          string
	binary, version []byte
}

func unpack(archive []byte, tag string, windows bool) ([]byte, error) {
	c := contents{seen: make(map[string]bool), target: "lana2a"}
	var err error
	if windows {
		c.target += ".exe"
		err = c.readZip(archive)
	} else {
		err = c.readTar(archive)
	}
	if err != nil {
		return nil, err
	}
	if len(c.binary) == 0 || "v"+strings.TrimSpace(string(c.version)) != tag {
		return nil, invalidArchive
	}
	return c.binary, nil
}

// No member paths are written to disk. Read only the executable and VERSION.
func (c *contents) member(name string, r io.Reader) error {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || c.seen[name] || len(c.seen) >= maxMembers {
		return invalidArchive
	}
	c.seen[name] = true
	var err error
	switch name {
	case c.target:
		c.binary, err = bounded(r, maxArchive)
	case "VERSION":
		c.version, err = bounded(r, 128)
	}
	return err
}

func (c *contents) readZip(data []byte) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range z.File {
		if !f.Mode().IsRegular() || f.UncompressedSize64 > maxArchive {
			return invalidArchive
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		err = c.member(f.Name, r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *contents) readTar(data []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	// Bound the entire stream, including skipped members and header padding.
	stream := &io.LimitedReader{R: gz, N: 2 * maxArchive}
	tr := tar.NewReader(stream)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil || h.Typeflag != tar.TypeReg || h.Size > maxArchive {
			return invalidArchive
		}
		if err := c.member(h.Name, tr); err != nil {
			return err
		}
	}
	if _, err := io.Copy(io.Discard, stream); err != nil || stream.N == 0 {
		return invalidArchive
	}
	return nil
}
