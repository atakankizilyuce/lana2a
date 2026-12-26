package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

const (
	testTag  = "v1.2.3"
	testName = "lana2a_v1.2.3_linux_amd64.tar.gz"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"v1.0.0-alpha.1", "v1.0.0", true},
		{"v0.2.1-beta.3", "v0.2.0", false},
		{"v0.0.0-rc.12", "v0.0.1", true},
		{"v1.0.0", "v1.0.0", false},
		{"v9.0.0", "v10.0.0", true},
		{"v1.16.0", "v1.15.10", false},
		{"v1.2.8", "v1.2.9", true},
		{"v1.2.18446744073709551616", "v1.2.99", false},
	} {
		got, err := Newer(tc.current, tc.latest)
		if err != nil || got != tc.want {
			t.Errorf("Newer(%q,%q) = %v, %v", tc.current, tc.latest, got, err)
		}
	}
	for _, bad := range []string{"", "dev", "1.2.3", "v1.2", "v01.0.0", "v1.0.0+meta", "v1.2.3-rc.0", "v1.2.3-alpha.01", "v1.2.3\n", "v1.2.3/../"} {
		if _, err := Newer(bad, testTag); err == nil {
			t.Errorf("accepted current %q", bad)
		}
		if _, err := Newer(testTag, bad); err == nil {
			t.Errorf("accepted target %q", bad)
		}
	}
	if _, err := Newer(testTag, "v2.0.0-beta.1"); err == nil {
		t.Fatal("accepted prerelease update")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func serve(t *testing.T, f transport) {
	t.Helper()
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = f
}

func response(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestLatest(t *testing.T) {
	for _, tc := range []struct {
		body   string
		status int
		want   string
		fail   bool
	}{
		{`{"tag_name":"v1.2.3","prerelease":false,"draft":false}`, 200, testTag, false},
		{"", 404, "", false},
		{"", 403, "", true},
		{"invalid", 200, "", true},
		{`{"tag_name":"v1.2.3","draft":true}`, 200, "", true},
		{`{"tag_name":"v1.2.3","prerelease":true}`, 200, "", true},
		{`{"tag_name":"v1.2.3-alpha.1"}`, 200, "", true},
		{`{"tag_name":"../v1.2.3"}`, 200, "", true},
	} {
		serve(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != latestURL || r.Method != "GET" {
				t.Fatal("unexpected release request")
			}
			return response(tc.status, tc.body)
		})
		got, err := Latest(t.Context())
		if got != tc.want || (err != nil) != tc.fail {
			t.Errorf("Latest with %d %q = %q, %v", tc.status, tc.body, got, err)
		}
	}
}

func TestFetchErrors(t *testing.T) {
	serve(t, func(r *http.Request) (*http.Response, error) { return nil, errors.New("sensitive redirect address") })
	if _, err := Latest(t.Context()); err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Latest(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := fetch(t.Context(), ":", 10); err == nil {
		t.Fatal("accepted invalid URL")
	}
	if _, err := bounded(strings.NewReader("toolong"), 3); err == nil {
		t.Fatal("accepted oversized body")
	}
}

func TestRedirects(t *testing.T) {
	request := func(url string) *http.Request {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	initial := request(assetBase)
	for _, tc := range []struct {
		target string
		via    []*http.Request
		allow  bool
	}{
		{"https://release-assets.githubusercontent.com/a", []*http.Request{initial}, true},
		{"https://objects.githubusercontent.com/a", []*http.Request{initial}, true},
		{"http://release-assets.githubusercontent.com/a", []*http.Request{initial}, false},
		{"https://example.org/a", []*http.Request{initial}, false},
		{"https://user@release-assets.githubusercontent.com/a", []*http.Request{initial}, false},
		{"https://release-assets.githubusercontent.com/a", []*http.Request{request(latestURL)}, false},
		{"https://release-assets.githubusercontent.com/a", []*http.Request{initial, initial, initial, initial}, false},
	} {
		if (allowRedirect(request(tc.target), tc.via) == nil) != tc.allow {
			t.Errorf("unexpected redirect decision for %q", tc.target)
		}
	}
}

func TestArchiveName(t *testing.T) {
	for _, system := range []string{"linux", "darwin", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			ext := ".tar.gz"
			if system == "windows" {
				ext = ".zip"
			}
			name, err := archiveName(testTag, system, arch)
			if err != nil || name != "lana2a_v1.2.3_"+system+"_"+arch+ext {
				t.Errorf("unexpected name %q, %v", name, err)
			}
		}
	}
	if _, err := archiveName(testTag, "linux", "386"); err == nil {
		t.Fatal("accepted unsupported platform")
	}
	if _, err := Download(t.Context(), "../"); err == nil {
		t.Fatal("accepted invalid release")
	}
}

func TestDownload(t *testing.T) {
	archive := fixture(t, false, member{"VERSION", "1.2.3\n"}, member{"lana2a", "app"})
	sums := fmt.Sprintf("%x  ./%s\n", sha256.Sum256(archive), testName)
	if matches([]byte(sums+sums), testName, archive) || matches([]byte(sums), "other", archive) {
		t.Fatal("ambiguous or missing checksum accepted")
	}
	for _, tc := range []struct {
		manifest              string
		status                int
		trusted, verified, ok bool
	}{
		{sums, 404, true, false, false},
		{"abc  ./" + testName, 200, true, false, false},
		{sums, 200, false, true, false},
		{sums, 200, true, true, true},
	} {
		serveRelease(t, tc.manifest, tc.status, archive)
		called := false
		got, err := download(t.Context(), testTag, testName, func(_ context.Context, tag, name string, manifest, data []byte) error {
			called = true
			if tag != testTag || name != testName || !bytes.Equal(archive, data) || string(manifest) != sums {
				t.Fatal("wrong verification inputs")
			}
			if !tc.trusted {
				return errors.New("untrusted")
			}
			return nil
		})
		if called != tc.verified || (err == nil) != tc.ok || (string(got) == "app") != tc.ok {
			t.Errorf("download = %q, %v, verified = %v", got, err, called)
		}
	}
	serve(t, func(r *http.Request) (*http.Response, error) { return response(404, "") })
	if _, err := Download(t.Context(), testTag); !errors.Is(err, errMissing) {
		t.Errorf("expected missing checksums on %s, got %v", runtime.GOOS, err)
	}
}

func serveRelease(t *testing.T, manifest string, status int, archive []byte) {
	t.Helper()
	serve(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case assetBase + testTag + "/SHA256SUMS":
			return response(200, manifest)
		case assetBase + testTag + "/" + testName:
			return response(status, string(archive))
		default:
			t.Fatalf("unexpected URL %q", r.URL)
		}
		return nil, nil
	})
}
