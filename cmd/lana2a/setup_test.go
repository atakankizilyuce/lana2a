package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/atakankizilyuce/lana2a/internal/lan"
	"github.com/zalando/go-keyring"
)

func testAdapters() ([]string, error) { return []string{"Wi-Fi", "Office LAN"}, nil }

func TestSetupUsageAndInput(t *testing.T) {
	sandbox(t)
	if !strings.Contains(command(t, "help"), "setup codex|claude|profile") || command(t, "setup", "--help") != setupUsage {
		t.Fatal("setup help is missing")
	}
	command(t, "setup", "profile", "--help")
	for _, args := range [][]string{
		{"setup"}, {"setup", "other"}, {"setup", "profile", "extra"}, {"setup", "profile", "--bad"},
		{"setup", "codex", "--name=bad name"}, {"setup", "profile", "--name="},
		{"setup", "profile", "--interface="}, {"setup", "profile", "--interface", "missing-interface"},
	} {
		if _, err := invoke(t, "", args...); err == nil {
			t.Fatalf("setup accepted invalid arguments %q", args)
		}
	}
	if _, err := invoke(t, "", "setup", "profile"); err == nil {
		t.Fatal("setup selected an adapter without input")
	}
	if _, err := app.Open(); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("failed setup created a credential")
	}
}

func TestSetupSelection(t *testing.T) {
	names, _ := testAdapters()
	var out bytes.Buffer
	got, err := chooseAdapter(t.Context(), names, "alice", strings.NewReader("2\r\n"), &out)
	if err != nil || got != "Office LAN" || !strings.Contains(out.String(), "@alice") || !strings.Contains(out.String(), "Office LAN") {
		t.Fatalf("unexpected selection: %q, %v, prompt %q", got, err, out.String())
	}
	for _, value := range []string{"", "\n", "0", "-1", "3", "text"} {
		if _, err := chooseAdapter(t.Context(), names, "alice", strings.NewReader(value), io.Discard); err == nil {
			t.Fatalf("unexpected selection for %q", value)
		}
	}
	if _, err := chooseAdapter(t.Context(), nil, "alice", strings.NewReader("1"), io.Discard); err == nil {
		t.Fatal("accepted an empty adapter list")
	}
	// A blocked reader must not prevent the interrupt handler from returning.
	in, writer := io.Pipe()
	defer in.Close()
	defer writer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := chooseAdapter(ctx, names, "alice", in, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected interruption result: %v", err)
	}
}

func TestSetupInteractiveOnLocalAdapter(t *testing.T) {
	sandbox(t)
	names, err := lan.EligibleAdapters()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Skip("no eligible local LAN adapter")
	}
	if _, err := invoke(t, "1\n", "setup", "profile"); err != nil {
		t.Fatal(err)
	}
	status := command(t, "status")
	if !strings.Contains(status, "@"+suggestedName()+" on "+names[0]) {
		t.Fatal("selected interface or proposed alias did not persist")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("CODEX_HOME"), "config.toml")); !os.IsNotExist(err) {
		t.Fatal("profile-only setup attempted MCP registration")
	}
}

func TestSetupReusesIdentityAndRegistration(t *testing.T) {
	sandbox(t)
	opt := setupOptions{target: "codex", name: "alice", adapter: "Wi-Fi"}
	if err := opt.apply(t.Context(), testAdapters); err != nil {
		t.Fatal(err)
	}
	command(t, "ttl", "2h")
	before := command(t, "status")
	command(t, "setup", "codex")
	command(t, "setup", "codex", "--interface", opt.adapter, "--name", opt.name)
	command(t, "setup", "profile")
	for _, flags := range [][]string{{"--name", "other"}, {"--interface", "other"}} {
		if _, err := invoke(t, "", append([]string{"setup", "codex"}, flags...)...); err == nil {
			t.Fatal("silently changed existing profile")
		}
	}
	if command(t, "status") != before {
		t.Fatal("setup changed the fingerprint, settings or name")
	}
	config, err := os.ReadFile(filepath.Join(os.Getenv("CODEX_HOME"), "config.toml"))
	if err != nil || strings.Count(string(config), "[mcp_servers.lana2a]") != 1 {
		t.Fatalf("expected exactly one MCP registration: %v", err)
	}
}

func TestSetupRetryAfterRegistrationFailure(t *testing.T) {
	sandbox(t)
	path := filepath.Join(os.Getenv("CODEX_HOME"), "config.toml")
	existing := []byte("[mcp_servers.lana2a]\ncommand = 'another-program'\n")
	if err := os.WriteFile(path, existing, 0600); err != nil {
		t.Fatal(err)
	}
	opt := setupOptions{target: "codex", adapter: "Office LAN"}
	if err := opt.apply(t.Context(), testAdapters); err == nil || !strings.Contains(err.Error(), "profile retained") {
		t.Fatalf("unexpected conflict handling: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, existing) {
		t.Fatal("existing MCP registration changed")
	}
	before := command(t, "status")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	command(t, "setup", "codex")
	if command(t, "status") != before {
		t.Fatal("retry changed the existing profile")
	}
}

func TestSetupCancellationAndUnavailableAdapters(t *testing.T) {
	sandbox(t)
	opt := setupOptions{target: "codex", adapter: "Wi-Fi"}
	ctx, cancel := context.WithCancel(t.Context())
	if err := opt.apply(ctx, func() ([]string, error) {
		cancel()
		return testAdapters()
	}); !errors.Is(err, context.Canceled) {
		t.Fatal("setup did not stop before creating a profile")
	}
	if err := opt.apply(ctx, testAdapters); !errors.Is(err, context.Canceled) {
		t.Fatal("setup ignored a cancelled context")
	}
	if err := opt.apply(t.Context(), func() ([]string, error) {
		return nil, io.ErrClosedPipe
	}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("lost interface enumeration error")
	}
	if _, err := app.Open(); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("setup created a credential after cancellation")
	}
	keyring.MockInitWithError(errors.New("locked"))
	if err := opt.apply(t.Context(), testAdapters); err == nil {
		t.Fatal("continued with a locked keyring")
	}
}

func TestSetupDoesNotReplaceUnavailableProfile(t *testing.T) {
	sandbox(t)
	initCLI(t)
	dir, err := app.Dir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.vault")
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, "", "setup", "codex"); err == nil {
		t.Fatal("setup accepted a corrupt profile")
	}
	keyring.MockInit()
	if _, err := invoke(t, "", "setup", "codex"); err == nil {
		t.Fatal("setup replaced a profile with a missing key")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "damaged" {
		t.Fatal("existing profile was overwritten")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("CODEX_HOME"), "config.toml")); !os.IsNotExist(err) {
		t.Fatal("registered MCP without a valid profile")
	}
}

func TestSetupRejectsUnsafeProfilePath(t *testing.T) {
	sandbox(t)
	dir, err := app.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "state.vault"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, "", "setup", "codex"); err == nil || !strings.Contains(err.Error(), "regular profile file") {
		t.Fatalf("unexpected result for non-file profile: %v", err)
	}
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(name, "")
	}
	if _, err := invoke(t, "", "setup", "codex"); err == nil {
		t.Fatal("configured MCP without a user directory")
	}
}

func TestSetupClaudeKeepsExistingProfileOnMissingClient(t *testing.T) {
	sandbox(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("LANA2A_CLAUDE_BIN", "relative")
	initCLI(t)
	before := command(t, "status")
	if _, err := invoke(t, "", "setup", "claude"); err == nil || !strings.Contains(err.Error(), "profile retained") {
		t.Fatalf("unexpected Claude registration result: %v", err)
	}
	if command(t, "status") != before {
		t.Fatal("failed client registration changed the existing profile")
	}
}
