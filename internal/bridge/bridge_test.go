package bridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

const (
	threadA = "01a2b2b4-6071-7171-974d-6d610b7658da"
	threadB = "01a2b2b4-6071-7171-974d-6d610b7658db"
)

func inventory(threads map[string]string) func(string, any, any) error {
	return func(method string, params, dst any) error {
		if method == "thread/loaded/list" {
			var ids []string
			for id := range threads {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			raw, _ := json.Marshal(map[string]any{"data": ids, "nextCursor": nil})
			return json.Unmarshal(raw, dst)
		}
		if method != "mcpServerStatus/list" {
			return errors.New("unexpected RPC")
		}
		p := params.(map[string]string)
		if p["serverName"] != "lana2a" {
			return errors.New("wrong server name")
		}
		instance := threads[p["threadId"]]
		if instance == "" {
			return errRequest
		}
		return json.Unmarshal([]byte(`{"data":[{"name":"lana2a","tools":{"inbox":{"_meta":{"lana2a.instance":"`+instance+`"}}}}]}`), dst)
	}
}

func TestResolveColdStartAndStaleThread(t *testing.T) {
	b := New()
	if b.Instance() == "" || New().Instance() == b.Instance() {
		t.Fatal("missing unique label")
	}
	for _, other := range []string{"", "different"} {
		id, err := b.resolve(inventory(map[string]string{threadA: other, threadB: b.Instance()}))
		if err != nil || id != threadB {
			t.Fatalf("resolve returned %q, %v", id, err)
		}
	}
	if err := b.Bind(threadB); err != nil {
		t.Fatal(err)
	}
	if err := b.Bind(threadA); err == nil {
		t.Fatal("accepted thread switch")
	}
	if _, err := b.resolve(inventory(map[string]string{threadA: b.Instance(), threadB: "stale"})); err == nil {
		t.Fatal("accepted stale thread")
	}
}

func TestResolveFailsClosed(t *testing.T) {
	b := New()
	for _, threads := range []map[string]string{
		{}, {threadA: b.Instance(), threadB: b.Instance()},
		{"arbitrary name": b.Instance()}, {threadA: "unknown"},
	} {
		if _, err := b.resolve(inventory(threads)); err == nil {
			t.Fatal("accepted ambiguous or missing thread")
		}
	}
	if err := b.Bind("--resume"); err == nil {
		t.Fatal("accepted invalid thread")
	}
	if err := b.Bind(threadA); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(queueParams(threadA, "request"))
	if err != nil || string(raw) != `{"clientUserMessageId":"request","input":[{"text":"`+Notice+`","type":"text"}],"threadId":"`+threadA+`"}` {
		t.Fatal(string(raw), err)
	}
}

func TestInstallCodex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	original := []byte("# keep\n[mcp_servers.other]\ncommand='hello'\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	exe := `C:\Program Files\LANA2A\lana2a.exe`
	for range 2 {
		if err := installCodex(path, exe); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(content, original) {
		t.Fatal("config prefix lost", err)
	}
	var cfg struct {
		Servers map[string]struct {
			Command string   `toml:"command"`
			Args    []string `toml:"args"`
			Vars    []string `toml:"env_vars"`
		} `toml:"mcp_servers"`
	}
	if err := toml.Unmarshal(content, &cfg); err != nil {
		t.Fatal(err)
	}
	server := cfg.Servers["lana2a"]
	if server.Command != exe || !reflect.DeepEqual(server.Args, []string{"mcp", "codex"}) || !slices.Contains(server.Vars, "DBUS_SESSION_BUS_ADDRESS") {
		t.Fatal("bad registration")
	}
	if err := installCodex(path, exe+"2"); err == nil {
		t.Fatal("overwrote another registration")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(content, after) {
		t.Fatal("mutated configuration")
	}
}

func TestRejectDuplicateRegistration(t *testing.T) {
	b := New()
	duplicate := func(method string, params, dst any) error {
		if err := inventory(map[string]string{threadA: b.Instance()})(method, params, dst); err != nil {
			return err
		}
		if s, ok := dst.(*status); ok {
			s.Data = append(s.Data, s.Data[0])
		}
		return nil
	}
	if _, err := b.resolve(duplicate); err == nil {
		t.Fatal("accepted duplicate MCP registrations")
	}
}
