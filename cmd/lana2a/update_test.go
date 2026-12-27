package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestUpdateCommandsRejectInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"rollback", "--yes"}, {"update", "--force"}, {"update", "--check", "v1.0.0"}} {
		if err := run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

type updateCase struct {
	name, command, reply, fail, calls, message string
}

func TestUpdateFlow(t *testing.T) {
	for _, tc := range []updateCase{
		{"no release", "update", "", "", "latest", "No stable"},
		{"offline", "update", "", "latest", "latest", ""},
		{"bad version", "update", "", "newer", "latest newer", ""},
		{"current", "update", "", "", "latest newer", "No newer"},
		{"check", "update --check", "", "", "latest newer", "available: v2.0.0"},
		{"unmanaged", "update", "", "check", "latest newer check", ""},
		{"deny", "update", "no\n", "", "latest newer check", "cancelled"},
		{"EOF", "update", "yes", "", "latest newer check", "cancelled"},
		{"verification", "update", "yes\n", "download", "latest newer check download", ""},
		{"interrupt", "update", "yes\n", "", "latest newer check download", "context canceled"},
		{"locked", "update", "yes\n", "apply", "latest newer check download apply", ""},
		{"install", "update", "YES\r\n", "", "latest newer check download apply", "Installed v2.0.0"},
		{"not managed", "rollback", "", "check", "check", ""},
		{"cancel", "rollback", "\n", "", "check", "cancelled"},
		{"missing backup", "rollback", "yes\n", "rollback", "check rollback", ""},
		{"restore", "rollback", "yes\n", "", "check rollback", "restored"},
	} {
		t.Run(tc.name, tc.run)
	}
}

func (tc updateCase) run(t *testing.T) {
	var calls []string
	var output strings.Builder
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	failure := errors.New("test failure")
	call := func(name string) error {
		calls = append(calls, name)
		if tc.fail == name {
			return failure
		}
		return nil
	}
	u := tc.fakeUpdater(t, &output, cancel, call)
	args := strings.Fields(tc.command)
	err := u.run(ctx, args[0], args[1:])
	tc.checkResult(t, calls, output.String(), err, failure)
}

func (tc updateCase) fakeUpdater(t *testing.T, output *strings.Builder, cancel context.CancelFunc, call func(string) error) updater {
	tag := "v2.0.0"
	if tc.name == "no release" {
		tag = ""
	}
	return updater{
		current: "v1.0.0", input: strings.NewReader(tc.reply), output: output,
		latest: func(context.Context) (string, error) { return tag, call("latest") },
		newer: func(current, latest string) (bool, error) {
			if current != "v1.0.0" || latest != tag {
				t.Fatal("version mismatch")
			}
			return tc.name != "current", call("newer")
		},
		check: func() error { return call("check") },
		download: func(_ context.Context, version string) ([]byte, error) {
			if version != tag {
				t.Fatal("release changed")
			}
			if tc.name == "interrupt" {
				cancel()
			}
			return []byte("verified"), call("download")
		},
		apply: func(data []byte) error {
			if string(data) != "verified" {
				t.Fatal("payload changed")
			}
			return call("apply")
		},
		rollback: func() error { return call("rollback") },
	}
}

func (tc updateCase) checkResult(t *testing.T, calls []string, output string, err, failure error) {
	t.Helper()
	if got := strings.Join(calls, " "); got != tc.calls {
		t.Fatalf("got %s, want %s", got, tc.calls)
	}
	switch {
	case tc.fail != "":
		if !errors.Is(err, failure) {
			t.Fatalf("missing failure: %v", err)
		}
	case strings.HasPrefix(tc.message, "cancel") || tc.message == "context canceled":
		if err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("unexpected cancellation: %v", err)
		}
	default:
		if err != nil || !strings.Contains(output, tc.message) {
			t.Fatalf("%v: %s", err, output)
		}
	}
}

func TestInterruptedConfirmation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	u := updater{input: strings.NewReader("yes\n"), output: &strings.Builder{}}
	if !errors.Is(u.confirm(ctx, "Install"), context.Canceled) {
		t.Fatal("ignored interrupt")
	}
}
