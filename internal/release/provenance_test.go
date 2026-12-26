package release

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Reuse the test executable as an offline GitHub CLI on every platform.
func TestMain(m *testing.M) {
	if v := os.Getenv("LANA2A_TEST_GH_VERSION"); v != "" {
		if slices.Equal(os.Args[1:], []string{"--version"}) {
			fmt.Println("gh version", v)
			os.Exit(0)
		}
		if validInvocation(os.Args[1:]) {
			os.Exit(0)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func validInvocation(args []string) bool {
	if len(args) < 3 {
		return false
	}
	path := args[2]
	expected := []string{"attestation", "verify", path, "--hostname", "github.com",
		"--repo", "atakankizilyuce/lana2a", "--source-ref", "refs/tags/v1.2.3",
		"--signer-workflow", "atakankizilyuce/lana2a/.github/workflows/release.yml", "--deny-self-hosted-runners"}
	if !slices.Equal(args, expected) || !filepath.IsAbs(path) {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	switch filepath.Base(path) {
	case "SHA256SUMS":
		return string(data) == "manifest"
	case testName:
		return string(data) == "archive"
	}
	return false
}

func TestVerifyWith(t *testing.T) {
	exe, err := os.Executable()
	check(t, err)
	t.Setenv("LANA2A_TEST_GH_VERSION", "2.70.0")
	if githubCLI(t.Context(), []string{"gh"}, t.TempDir()) != "" {
		t.Fatal("accepted a relative verifier")
	}
	for _, tc := range []struct {
		version, manifest, archive string
		ok                         bool
	}{
		{"2.70.0", "manifest", "archive", true},
		{"2.69.0", "manifest", "archive", false},
		{"unknown", "manifest", "archive", false},
		{"2.71.0", "invalid", "archive", false},
		{"2.71.0", "manifest", "invalid", false},
	} {
		t.Setenv("LANA2A_TEST_GH_VERSION", tc.version)
		err := verifyWith(t.Context(), []string{exe}, testTag, testName, []byte(tc.manifest), []byte(tc.archive))
		if (err == nil) != tc.ok {
			t.Errorf("verification for %v returned %v", tc, err)
		}
	}
}

func TestVerifierPaths(t *testing.T) {
	for _, system := range []string{"windows", "darwin", "linux"} {
		if len(cliPaths(system)) == 0 {
			t.Errorf("missing CLI location for %s", system)
		}
	}
	if err := attest(t.Context(), t.TempDir(), "", testTag, "../escape", nil); err == nil {
		t.Fatal("invalid archive path")
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", filepath.Join(dir, "absent"))
	t.Setenv("TMP", filepath.Join(dir, "absent"))
	t.Setenv("TEMP", filepath.Join(dir, "absent"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := verifyProvenance(ctx, testTag, testName, nil, nil); err == nil {
		t.Fatal("verification bypassed missing temporary directory")
	}
}
