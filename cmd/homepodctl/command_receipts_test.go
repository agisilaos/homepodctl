package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func TestNativeRunDispatch(t *testing.T) {
	const name = "  Office Mix  "
	old, oldQuiet := runNativeShortcut, quiet
	t.Cleanup(func() { runNativeShortcut, quiet = old, oldQuiet })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	runNativeShortcut = func(got context.Context, shortcut string) error {
		calls++
		if got != ctx || shortcut != name {
			t.Errorf("unexpected context or shortcut %q", shortcut)
		}
		return nil
	}
	quiet = true
	human := captureStdout(t, func() { cmdNativeRun(ctx, []string{"--shortcut", name, "--dry-run"}) })
	if human != "" || calls != 0 {
		t.Errorf("quiet preview printed %q, dispatched %d times", human, calls)
	}
	for _, preview := range []bool{true, false} {
		args := []string{"--shortcut", name, "--json"}
		wantCalls := 1
		if preview {
			args = append(args, "--dry-run")
			wantCalls = 0
		}
		out := captureStdout(t, func() { cmdNativeRun(ctx, args) })
		var receipt actionResult
		if json.Unmarshal([]byte(out), &receipt) != nil || !receipt.OK || receipt.Action != "native-run" || receipt.Shortcut != name || receipt.DryRun != preview || calls != wantCalls {
			t.Fatalf("preview=%v calls=%d receipt=%s", preview, calls, out)
		}
	}
}

func TestNativeRunFailures(t *testing.T) {
	old := runNativeShortcut
	t.Cleanup(func() { runNativeShortcut = old })
	calls := 0
	runNativeShortcut = func(context.Context, string) error {
		calls++
		return &native.ShortcutError{Name: "Demo", Err: os.ErrNotExist}
	}
	for _, tc := range []struct {
		name, code string
		calls      int
	}{{"  ", "USAGE_ERROR", 0}, {"Demo", "BACKEND_ERROR", 1}} {
		out, recovered := captureStdoutAndRecover(t, func() { cmdNativeRun(t.Context(), []string{"--shortcut", tc.name, "--json"}) })
		fatal, ok := recovered.(cliFatal)
		if !ok || classifyErrorCode(fatal.err) != tc.code || out != "" || calls != tc.calls {
			t.Errorf("%q: got %q, %+v, calls=%d", tc.name, out, recovered, calls)
		}
	}
}

func TestTransportFailureBoundaries(t *testing.T) {
	r := recordPlayBackend(t)
	cause := errors.New("transport failed")
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdTransport(t.Context(), []string{"--json"}, "prev", func(context.Context) error { return cause })
	})
	fatal, ok := recovered.(cliFatal)
	if !ok || !errors.Is(fatal.err, cause) || out != "" || len(r.calls) != 0 {
		t.Errorf("failed transport: %q, %v, %v", out, recovered, r.calls)
	}
	r.nowErr = errors.New("observation failed")
	out = captureStdout(t, func() {
		cmdTransport(t.Context(), []string{"--json"}, "next", func(context.Context) error { r.calls = append(r.calls, "next"); return nil })
	})
	var receipt map[string]any
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	if _, present := receipt["nowPlaying"]; present || receipt["action"] != "next" || receipt["ok"] != true || !slices.Equal(r.calls, []string{"next", "now"}) {
		t.Errorf("successful transport: %s, calls %v", out, r.calls)
	}
}

func TestCLITransportScripts(t *testing.T) {
	cli := newCLIHarness(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	// Read the script as data. Observations must never be treated as commands.
	const stub = `#!/bin/sh
script=$(/bin/cat)
case "$script" in
 *'player state as text'*) echo paused ;;
 *'every AirPlay device'*) echo '[]' ;;
 *) printf '%s\n' "$script" >> "$TRANSPORT_LOG" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	cli.env = append(cli.env, "PATH="+dir, "TRANSPORT_LOG="+log)
	for _, tc := range []struct{ command, script string }{{"pause", "pause"}, {"stop", "stop"}, {"next", "next track"}, {"prev", "previous track"}} {
		if err := os.WriteFile(log, nil, 0600); err != nil {
			t.Fatal(err)
		}
		got := cli.run(t, tc.command, "--json")
		var receipt actionResult
		if got.ExitCode != 0 || json.Unmarshal([]byte(got.Stdout), &receipt) != nil || !receipt.OK || receipt.Action != tc.command || receipt.NowPlaying == nil || receipt.NowPlaying.PlayerState != "paused" {
			t.Errorf("%s receipt: %+v", tc.command, got)
		}
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		want := "tell application \"Music\" " + tc.script + " end tell"
		if strings.Join(strings.Fields(string(data)), " ") != want {
			t.Errorf("%s script = %q, want %q", tc.command, data, want)
		}
	}
}
