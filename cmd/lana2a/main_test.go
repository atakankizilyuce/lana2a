package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atakankizilyuce/lana2a/internal/app"
	"github.com/zalando/go-keyring"
)

// The CLI uses process-wide streams and a global keyring provider. Keep these
// tests serial and redirect every platform's profile root before calling run.
func sandbox(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "CODEX_HOME"} {
		t.Setenv(name, home)
	}
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
}

func invoke(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "input"), filepath.Join(dir, "output")
	if err := os.WriteFile(in, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = stdin, stdout
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	runErr := run(t.Context(), args)
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data)), runErr
}

func command(t *testing.T, args ...string) string {
	t.Helper()
	out, err := invoke(t, "", args...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

// Initializing a profile checks that an interface exists. No listener is started.
func initCLI(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) == 0 {
		t.Fatalf("enumerating local interfaces: %v", err)
	}
	name := interfaces[0].Name
	command(t, "init", "--interface", name, "--name", "alice")
	return name
}

func TestPublicCommands(t *testing.T) {
	sandbox(t)
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		if command(t, args...) != usage {
			t.Errorf("unexpected help for %v", args)
		}
	}
	if command(t, "--version") != version || command(t, "version") != version {
		t.Error("version should report the build version")
	}
	command(t, "interfaces")
	command(t, "install", "codex")
	command(t, "install", "codex")
	config, err := os.ReadFile(filepath.Join(os.Getenv("CODEX_HOME"), "config.toml"))
	if err != nil || strings.Count(string(config), "[mcp_servers.lana2a]") != 1 {
		t.Fatalf("expected a single Codex entry in the test profile: %v", err)
	}
	if _, err := invoke(t, "", "status"); err == nil {
		t.Fatal("status before init succeeded")
	}
}

func TestProfileSettings(t *testing.T) {
	sandbox(t)
	iface := initCLI(t)
	command(t, "interface", iface)
	if out := command(t, "status"); !strings.Contains(out, "@alice on "+iface) || !strings.Contains(out, "TTL 24h0m0s") {
		t.Fatal("unexpected default identity or message TTL")
	}
	for _, ttl := range []string{"1m", "720h", "45m"} {
		command(t, "ttl", ttl)
		d, _ := time.ParseDuration(ttl)
		if !strings.Contains(command(t, "status"), "TTL "+d.String()) {
			t.Errorf("TTL %s did not persist", ttl)
		}
	}
	// A directory with spaces must not become a public project identifier.
	t.Chdir(t.TempDir())
	if err := os.Mkdir("private project", 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir("private project")
	for _, args := range [][]string{
		{"unknown"}, {"install", "unknown"}, {"init"}, {"init", "--unknown"},
		{"init", "--interface", iface}, {"init", "--interface", "missing-lana2a-adapter"},
		{"interface"}, {"interface", "missing-lana2a-adapter"},
		{"mcp"}, {"mcp", "invalid"}, {"mcp", "codex", "../invalid"},
		{"forget"}, {"forget", "unknown"}, {"policy"}, {"pair"}, {"pair", "alice"},
		{"ttl"}, {"ttl", "forever"}, {"ttl", "59s"}, {"ttl", "721h"},
	} {
		if _, err := invoke(t, "", args...); err == nil {
			t.Errorf("unexpected success for %v", args)
		}
	}
	if !strings.Contains(command(t, "status"), "TTL 45m0s") {
		t.Fatal("invalid TTL changed persisted settings")
	}
}

func TestPairPolicyAndRevoke(t *testing.T) {
	sandbox(t)
	initCLI(t)
	self := command(t, "invite")
	if !strings.HasPrefix(self, "lana2a://invite/") {
		t.Fatal("missing invitation URL")
	}
	if _, err := invoke(t, self, "pair", "self"); err == nil {
		t.Fatal("accepted own invitation")
	}

	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	peer := app.State{Key: key}
	if _, err := invoke(t, peer.InviteLink()+"\r\n", "pair", "bob"); err != nil {
		t.Fatal(err)
	}
	if out := command(t, "status"); !strings.Contains(out, "@bob  pending") || strings.Contains(out, peer.Invite) {
		t.Fatal("pending contact missing or invitation leaked")
	}
	if _, err := invoke(t, "", "policy", "bob", "*", "auto"); err == nil {
		t.Fatal("pending contact accepted a trust policy")
	}

	// Simulate the remote approval transition locally, with no running client.
	v, err := app.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Update(func(s *app.State) error {
		s.Contacts[peer.ID()] = app.Contact{Name: "bob"}
		return s.Queue(peer.ID(), app.Frame{
			Kind: "ask", ID: rand.Text(), From: "frontend",
			Text: "private draft", Expires: time.Now().Add(time.Hour).Unix(),
		})
	}); err != nil {
		t.Fatal(err)
	}
	command(t, "policy", "bob", "frontend", "auto-read")
	out := command(t, "status")
	for _, want := range []string{"@bob  paired", "frontend:auto-read", "frontend ask queued"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing status field %q", want)
		}
	}
	if strings.Contains(out, "private draft") {
		t.Fatal("status disclosed message content")
	}
	command(t, "forget", "bob")
	if out := command(t, "status"); strings.Contains(out, "@bob") || strings.Contains(out, "queued") {
		t.Fatal("contact or pending message survived revocation")
	}
}

func TestDamagedProfileFailsClosed(t *testing.T) {
	sandbox(t)
	initCLI(t)
	dir, err := app.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.vault"), []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status"}, {"invite"}, {"mcp", "invalid"}} {
		if out, err := invoke(t, "", args...); err == nil || out != "" {
			t.Errorf("%v should fail without output for a damaged profile", args)
		}
	}
}

func TestProjectAliasLifecycle(t *testing.T) {
	sandbox(t)
	initCLI(t)
	t.Chdir(t.TempDir())
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the actual entry point and confirm registration survives a reload.
	args := os.Args
	defer func() { os.Args = args }()
	os.Args = []string{"lana2a", "project", "api"}
	main()

	v, err := app.Open()
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"project"}, {"project", "a", "b"}, {"project", "../private"}, {"install"}} {
		if _, err := invoke(t, "", args...); err == nil {
			t.Errorf("unexpected success for %v", args)
		}
	}
	t.Chdir(t.TempDir())
	if _, err := invoke(t, "", "project", "API"); err == nil {
		t.Fatal("same alias accepted for two directories")
	}
	state, err := v.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Projects) != 1 || state.Project(here, "codex") != "api" || state.Project(here, "claude") != "api" {
		t.Fatal("the chosen public label must apply to this directory only")
	}
}

func TestMissingWorkingDirectory(t *testing.T) {
	sandbox(t)
	initCLI(t)
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Remove(dir); err != nil {
		t.Skip("platform does not allow removing an active working directory")
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("platform retains the previous working directory")
	}
	for _, args := range [][]string{{"project", "api"}, {"mcp", "invalid"}} {
		if err := run(t.Context(), args); err == nil {
			t.Errorf("%v requires a valid working directory", args)
		}
	}
}
