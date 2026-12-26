// Package release fetches stable, attested LANA2A releases on explicit request.
package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	repository = "atakankizilyuce/lana2a"
	latestURL  = "https://api.github.com/repos/" + repository + "/releases/latest"
	assetBase  = "https://github.com/" + repository + "/releases/download/"
	maxArchive = 64 << 20
)

var (
	version    = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.[1-9][0-9]*)?$`)
	errMissing = errors.New("release resource not found")
)

func stable(tag string) bool {
	return !strings.Contains(tag, "-") && version.MatchString(tag)
}

// Newer compares a stable release with an installed release or prerelease.
func Newer(current, latest string) (bool, error) {
	if !stable(latest) || !version.MatchString(current) {
		return false, errors.New("expected LANA2A release versions and a stable update target")
	}
	base, _, preview := strings.Cut(current, "-")
	installed := strings.Split(base[1:], ".")
	for i, next := range strings.Split(latest[1:], ".") {
		// Numeric components have no leading zeroes. Comparing lengths first
		// avoids rounding and overflow even for very large version numbers.
		if len(next) != len(installed[i]) {
			return len(next) > len(installed[i]), nil
		}
		if next != installed[i] {
			return next > installed[i], nil
		}
	}
	return preview, nil
}

func allowRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	allowed := u.Host == "release-assets.githubusercontent.com" || u.Host == "objects.githubusercontent.com"
	if len(via) == 0 || len(via) > 3 || via[0].URL.Host != "github.com" || u.Scheme != "https" || u.User != nil || !allowed {
		return errors.New("unexpected GitHub release redirect")
	}
	return nil
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 2 * time.Minute, CheckRedirect: allowRedirect}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Redirect URLs may include temporary credentials.
		return nil, errors.New("cannot download from GitHub, check network and proxy settings")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, errMissing
	case http.StatusOK:
		return bounded(resp.Body, limit)
	default:
		return nil, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
}

func bounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("release content exceeds size limit")
	}
	return data, err
}

// Latest returns an empty tag without error when no stable release is published.
func Latest(ctx context.Context) (string, error) {
	data, err := fetch(ctx, latestURL, 2<<20)
	if errors.Is(err, errMissing) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var metadata struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if json.Unmarshal(data, &metadata) != nil || metadata.Draft || metadata.Prerelease || !stable(metadata.Tag) {
		return "", errors.New("invalid stable release metadata")
	}
	return metadata.Tag, nil
}

func archiveName(tag, system, arch string) (string, error) {
	if !stable(tag) {
		return "", errors.New("a stable release tag is required")
	}
	extension := map[string]string{"linux": ".tar.gz", "darwin": ".tar.gz", "windows": ".zip"}[system]
	if extension == "" || (arch != "amd64" && arch != "arm64") {
		return "", errors.New("no LANA2A release for this platform")
	}
	return "lana2a_" + tag + "_" + system + "_" + arch + extension, nil
}

// Download returns only the executable from the matching, verified archive.
func Download(ctx context.Context, tag string) ([]byte, error) {
	name, err := archiveName(tag, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	return download(ctx, tag, name, verifyProvenance)
}

type verifier func(ctx context.Context, tag, name string, sums, archive []byte) error

func download(ctx context.Context, tag, name string, verify verifier) ([]byte, error) {
	base := assetBase + tag + "/"
	sums, err := fetch(ctx, base+"SHA256SUMS", 64<<10)
	if err != nil {
		return nil, fmt.Errorf("download SHA256SUMS: %w", err)
	}
	archive, err := fetch(ctx, base+name, maxArchive)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	if !matches(sums, name, archive) {
		return nil, errors.New("missing, ambiguous or incorrect release checksum")
	}
	if err := verify(ctx, tag, name, sums, archive); err != nil {
		return nil, err
	}
	return unpack(archive, tag, strings.HasSuffix(name, ".zip"))
}

func matches(sums []byte, name string, archive []byte) bool {
	sum := sha256.Sum256(archive)
	found := false
	for line := range strings.Lines(string(sums)) {
		// scripts/package.sh runs sha256sum with ./<archive> paths.
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "./") != name {
			continue
		}
		if found || fields[0] != hex.EncodeToString(sum[:]) {
			return false
		}
		found = true
	}
	return found
}
