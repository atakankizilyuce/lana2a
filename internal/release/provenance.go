package release

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const minimumCLI = "v2.70.0"

func cliPaths(system string) []string {
	switch system {
	case "windows":
		return []string{`C:\Program Files\GitHub CLI\gh.exe`}
	case "darwin":
		return []string{"/opt/homebrew/bin/gh", "/usr/local/bin/gh", "/usr/bin/gh"}
	default:
		return []string{"/usr/local/bin/gh", "/usr/bin/gh"}
	}
}

func verifyProvenance(ctx context.Context, tag, name string, sums, archive []byte) error {
	return verifyWith(ctx, cliPaths(runtime.GOOS), tag, name, sums, archive)
}

func verifyWith(ctx context.Context, paths []string, tag, name string, sums, archive []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "lana2a-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cli := githubCLI(ctx, paths, dir)
	if cli == "" {
		return fmt.Errorf("install GitHub CLI %s or later in a standard location to verify releases", minimumCLI)
	}
	// The attested manifest binds the platform-specific filename to the digest.
	// Verifying the archive alone could accept another platform's signed build.
	if err := attest(ctx, dir, cli, tag, "SHA256SUMS", sums); err != nil {
		return err
	}
	return attest(ctx, dir, cli, tag, name, archive)
}

// Never look up a verification tool on the invoking project's PATH.
func githubCLI(ctx context.Context, paths []string, dir string) string {
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		cmd := exec.CommandContext(ctx, path, "--version")
		cmd.Dir = dir
		output, err := cmd.Output()
		fields := strings.Fields(string(output))
		if err != nil || len(fields) < 3 || fields[0] != "gh" || fields[1] != "version" {
			continue
		}
		if old, err := Newer("v"+fields[2], minimumCLI); err == nil && !old {
			return path
		}
	}
	return ""
}

func attest(ctx context.Context, dir, cli, tag, name string, data []byte) error {
	if filepath.Base(name) != name || name == ".." {
		return errors.New("invalid release file name")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, cli, "attestation", "verify", path,
		"--hostname", "github.com", "--repo", repository, "--source-ref", "refs/tags/"+tag,
		"--signer-workflow", repository+"/.github/workflows/release.yml", "--deny-self-hosted-runners")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("GitHub provenance verification failed for %s, check gh authentication and release attestations: %w", name, err)
	}
	return nil
}
