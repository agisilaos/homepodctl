package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

func TestPlanFailureMessage(t *testing.T) {
	cli := newCLIHarness(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
	for _, tc := range []struct {
		args         []string
		code, detail string
		childExit    int
	}{
		{[]string{"native-run"}, "USAGE_ERROR", "--shortcut is required", 2},
		{[]string{"automation", "run", "-f", "-"}, "AUTOMATION_VALIDATION_ERROR", "steps", 3},
	} {
		for _, asJSON := range []bool{false, true} {
			args := append([]string{"plan"}, tc.args...)
			if asJSON {
				args = append(args, "--json")
			}
			got := cli.runInput(t, "version: \"1\"\nname: test\nsteps: []\n", args...)
			if got.ExitCode != exitGeneric || got.Stdout != "" {
				t.Fatalf("%v: %+v", args, got)
			}
			message := got.Stderr
			if asJSON {
				var resp jsonErrorResponse
				if err := json.Unmarshal([]byte(message), &resp); err != nil || resp.OK || resp.Error.ExitCode != 1 || resp.Error.Code != "GENERIC_ERROR" {
					t.Fatalf("bad outer error: %v, %s", err, message)
				}
				message = resp.Error.Message
			}
			if !strings.Contains(message, tc.detail) || !strings.Contains(message, fmt.Sprintf("%s, exit %d", tc.code, tc.childExit)) || strings.Contains(message, `"message"`) {
				t.Errorf("%v: %s", args, message)
			}
		}
	}
	verboseResult := cli.run(t, "--verbose", "plan", "native-run")
	if !strings.Contains(verboseResult.Stderr, `"exitCode": 2`) {
		t.Errorf("missing verbose context: %+v", verboseResult)
	}
}

func TestMusicReadTimeoutHint(t *testing.T) {
	old := verbose
	defer func() { verbose = old }()
	verbose = false
	e := &music.ScriptError{Err: errors.New("read error"), Output: "private details: AppleEvent timed out (-1712)"}
	wrapped := fmt.Errorf("read: %w", e)
	c := inferStatusConnection(wrapped)
	if c.Music != "unreachable" || c.Automation != "unknown" {
		t.Errorf("connection=%+v", c)
	}
	for _, msg := range []string{formatError(wrapped), tuiErrorText(wrapped, false), c.Message} {
		if !strings.Contains(msg, "timed out") || strings.Contains(msg, "private details") {
			t.Errorf("message=%q", msg)
		}
	}
	verbose = true
	if !strings.Contains(formatError(wrapped), "private details") || !strings.Contains(tuiErrorText(wrapped, true), "private details") {
		t.Fatal("verbose context missing")
	}
	verbose = false
	e.Uncertain = true
	if !strings.Contains(formatError(wrapped), "uncertain") || !strings.Contains(tuiErrorText(wrapped, false), "uncertain") {
		t.Fatal("timeout masked uncertain outcome")
	}
}

func TestDecodePlanPreviewRejectsIncompleteResponses(t *testing.T) {
	for _, tc := range []struct{ command, data, want string }{
		{"run", "  ", "empty output"},
		{"run", "[", "valid JSON"},
		{"run", "null", "successful preview"},
		{"run", `{"action":"run","ok":false,"dryRun":true}`, "successful preview"},
		{"run", `{"action":"run","ok":true}`, "dry run for run"},
		{"play", `{"action":"run","ok":true,"dryRun":true}`, "dry run for play"},
		{"play", `{"action":"play","ok":true,"dryRun":"true"}`, "dry run for play"},
		{"automation", `{"ok":true,"mode":"run","steps":[{}]}`, "automation dry run"},
		{"automation", `{"ok":true,"mode":"dry-run","steps":[]}`, "steps"},
		{"automation", `{"ok":true,"mode":"dry-run","steps":[null]}`, "steps"},
	} {
		got, err := decodePlanPreview(tc.command, []byte(tc.data))
		if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %q: got %v, %v", tc.command, tc.data, got, err)
		}
	}
}

func TestPlanMatchesDirectPreviews(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	if got := cli.run(t, "config", "set", "aliases.wake.shortcut", "Wake"); got.ExitCode != 0 {
		t.Fatal(got)
	}
	for _, args := range [][]string{
		{"play", "Focus", "--room", "Living Room", "--shuffle=false", "--volume=0"},
		{"run", "wake"}, {"volume", "0", "Den"}, {"vol", "55", "Den"}, {"out", "set", "Den"},
		{"native-run", "--shortcut", "Tea"},
	} {
		t.Run(args[0], func(t *testing.T) {
			direct := cli.run(t, append(args, "--json", "--dry-run")...)
			wrapped := cli.run(t, append(append([]string{"plan"}, args...), "--json")...)
			var want map[string]any
			var resp planResponse
			if direct.ExitCode != 0 || wrapped.ExitCode != 0 || json.Unmarshal([]byte(direct.Stdout), &want) != nil || json.Unmarshal([]byte(wrapped.Stdout), &resp) != nil || !resp.OK || !reflect.DeepEqual(resp.Plan, want) {
				t.Fatalf("direct=%+v wrapper=%+v", direct, wrapped)
			}
		})
	}
}

func TestPlanTextSummaries(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	play := cli.run(t, "plan", "play", "--playlist-id", "A", "--room", "Living Room", "--volume=0", "--shuffle=false")
	if play.ExitCode != 0 || play.Stdout != "plan command=play action=play backend=airplay dry_run=true rooms=[\"Living Room\"] playlist_id=\"A\" volume=0 shuffle=false\n" {
		t.Fatal(play)
	}
	routine := cli.runInput(t, `{"version":"1","name":"Two steps","steps":[{"type":"transport","action":"stop"},{"type":"transport","action":"stop"}]}`, "plan", "automation", "run", "-f", "-")
	if routine.ExitCode != 0 || routine.Stdout != "plan command=automation name=\"Two steps\" mode=dry-run ok=true steps=2\n" {
		t.Fatal(routine)
	}
}

func TestPreviewEncoding(t *testing.T) {
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	if _, err := decodePlanPreview("run", []byte("{")); !errors.As(err, &syntax) {
		t.Fatal(err)
	}
	if _, err := decodePlanPreview("run", []byte("[]")); !errors.As(err, &mismatch) {
		t.Fatal(err)
	}
	prefix := "\r\n  {\"ok\":true,\"action\":\"run\",\"dryRun\":true,\"rooms\":[\"�"
	if got, err := decodePlanPreview("run", []byte(prefix+"\xffPRIVATE\"]}")); got != nil || err == nil || !strings.Contains(err.Error(), fmt.Sprintf("invalid UTF-8 (line 2, byte column %d)", len(prefix)-1)) || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal(got, err)
	}
	if got, err := decodePlanPreview("run", []byte(prefix+"\\u03c0\"]}")); err != nil || !reflect.DeepEqual(got["rooms"], []any{"�π"}) {
		t.Fatal(got, err)
	}
}
