package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
)

func TestAutomationStdinPreviews(t *testing.T) {
	cli := newCLIHarness(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
	const input = "version: \"1\"\nname: piped\nsteps: [{type: transport, action: stop}]\n"
	for _, flag := range []string{"-f", "--file"} {
		result := cli.runInput(t, input, "plan", "automation", "run", flag, "-", "--json")
		var response planResponse
		if err := json.Unmarshal([]byte(result.Stdout), &response); err != nil || result.ExitCode != 0 || !response.OK || response.Plan["name"] != "piped" || response.Plan["mode"] != "dry-run" {
			t.Errorf("%s stdin preview: %+v (%v)", flag, result, err)
		}
	}
	result := cli.runInput(t, input, "automation", "run", "-f", "-", "--dry-run", "--no-input=bad", "--json")
	if result.ExitCode != exitUsage || result.Stdout != "" || !strings.Contains(result.Stderr, "invalid --no-input") {
		t.Errorf("bad --no-input: %+v", result)
	}
}

func TestAutomationVolumeRejectsBlankRoom(t *testing.T) {
	step := automationStep{Type: "volume.set", Rooms: []string{"Study", "  "}, Value: intPtr(0)}
	if err := validateAutomationStep(2, step); err == nil || !strings.Contains(err.Error(), "steps[2].rooms[1]") {
		t.Fatalf("blank room: %v", err)
	}
}

func TestAutomationWaitStopsPolling(t *testing.T) {
	old := playbackApp.nowPlayingFn
	t.Cleanup(func() { playbackApp.nowPlayingFn = old })
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) {
			calls++
			return music.NowPlaying{PlayerState: "paused"}, nil
		}
		wait := automationWait{State: "playing", timeout: 1500 * time.Millisecond}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := wait.execute(ctx, nil); !errors.Is(err, context.Canceled) || calls != 0 {
			t.Errorf("canceled wait: %v, %d reads", err, calls)
		}
		ctx, cancel = context.WithCancel(t.Context())
		time.AfterFunc(100*time.Millisecond, cancel)
		calls = 0
		start := time.Now()
		if err := wait.execute(ctx, nil); !errors.Is(err, context.Canceled) || calls != 1 || time.Since(start) != 100*time.Millisecond {
			t.Errorf("interrupted wait: %v, %d reads after %v", err, calls, time.Since(start))
		}
		calls = 0
		start = time.Now()
		if err := wait.execute(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "wait timeout") || calls != 3 || time.Since(start) != wait.timeout {
			t.Errorf("expired wait: %v, %d reads after %v", err, calls, time.Since(start))
		}
	})
}

func TestAutomationValidationDiagnostics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ input, want string }{
		{"  \n", "automation file is empty"},
		{"{", "invalid automation JSON"},
		{"version: 1\nname: ' '\nsteps: []", "name: required"},
		{"version: 1\nname: a", "steps: must contain"},
	} {
		doc, err := parseAutomationBytes([]byte(tc.input))
		if err == nil {
			err = validateAutomation(doc)
		}
		if err == nil || classifyErrorCode(err) != "AUTOMATION_VALIDATION_ERROR" || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: got %v, want %s", tc.input, err, tc.want)
		}
	}
	for _, tc := range []struct {
		defaults automationDefaults
		want     string
	}{
		{automationDefaults{Backend: "other"}, "defaults.backend"},
		{automationDefaults{Rooms: []string{"A", " "}}, "defaults.rooms[1]"},
		{automationDefaults{Volume: intPtr(-1)}, "defaults.volume"},
	} {
		if err := validateAutomationDefaults("defaults", tc.defaults); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.want, err)
		}
	}
}

func TestAutomationStepConstraints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		step automationStep
		want string
	}{
		{automationStep{}, ".type: required"},
		{automationStep{Type: "other"}, ".type: unsupported"},
		{automationStep{Type: "out.set"}, ".rooms: required"},
		{automationStep{Type: "out.set", Rooms: []string{" "}}, ".rooms[0]"},
		{automationStep{Type: "play"}, ": play requires exactly one"},
		{automationStep{Type: "play", Query: " ", PlaylistID: "\t"}, ": play requires exactly one"},
		{automationStep{Type: "play", Query: " ", PlaylistID: "A"}, ""},
		{automationStep{Type: "volume.set"}, ".value: required"},
		{automationStep{Type: "volume.set", Value: intPtr(0)}, ""},
		{automationStep{Type: "volume.set", Value: intPtr(100)}, ""},
		{automationStep{Type: "volume.set", Value: intPtr(101)}, ".value: expected"},
		{automationStep{Type: "wait", State: "paused"}, ".timeout: required"},
		{automationStep{Type: "wait", State: "paused", Timeout: "soon"}, ".timeout: invalid"},
		{automationStep{Type: "wait", State: "paused", Timeout: "999ms"}, ".timeout: expected"},
		{automationStep{Type: "wait", State: "paused", Timeout: "1s"}, ""},
		{automationStep{Type: "wait", State: "paused", Timeout: "10m"}, ""},
		{automationStep{Type: "wait", State: "paused", Timeout: "10m1ms"}, ".timeout: expected"},
		{automationStep{Type: "transport", Action: "pause"}, ".action: only"},
	} {
		doc := automationFile{Version: "1", Name: "check", Steps: []automationStep{{Type: "transport", Action: "stop"}, tc.step}}
		_, err := compileAutomationPlan(nil, &doc)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%+v: %v", tc.step, err)
			}
		} else if err == nil || classifyExitCode(err) != exitConfig || !strings.HasPrefix(err.Error(), "steps[1]"+tc.want) {
			t.Errorf("%+v: got %v, want %s", tc.step, err, tc.want)
		}
	}
}

func TestAutomationNullRoomEntries(t *testing.T) {
	for _, tc := range []struct{ body, path string }{
		{"steps: [{type: volume.set, value: 10, rooms: [null]}]", "steps[0].rooms[0]"},
		{"steps: [{type: out.set, rooms: [Office, ~]}]", "steps[0].rooms[1]"},
		{"defaults: {rooms: [null]}\nsteps: [{type: play, query: Mix}]", "defaults.rooms[0]"},
	} {
		doc, err := parseAutomationBytes([]byte("version: \"1\"\nname: test\n" + tc.body))
		if err == nil {
			err = validateAutomation(doc)
		}
		if err == nil || classifyExitCode(err) != exitConfig || !strings.Contains(err.Error(), tc.path) {
			t.Errorf("%s: got %v, want validation error at %s", tc.body, err, tc.path)
		}
	}
}

func TestPlanInvalidFlagDoesNotWaitForStdin(t *testing.T) {
	cli := newCLIHarness(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd := exec.Command(cli.bin, "plan", "automation", "run", "-f", "-", "--no-input=bad", "--json")
	cmd.Env = append(cli.env, "PATH="+t.TempDir())
	cmd.Stdin = r
	// A regression must not leave the child waiting indefinitely for EOF.
	timeout := time.AfterFunc(5*time.Second, func() { w.Close() })
	defer timeout.Stop()
	out, err := cmd.CombinedOutput()
	if !timeout.Stop() {
		t.Fatal("plan waited for EOF despite an invalid flag")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitGeneric || !strings.Contains(string(out), "invalid --no-input") {
		t.Fatalf("err=%v, output=%s", err, out)
	}
}

func TestAutomationQuotedNullIsARoomName(t *testing.T) {
	doc, err := parseAutomationBytes([]byte("version: \"1\"\nname: test\nsteps: [{type: volume.set, value: 10, rooms: ['null']}]"))
	if err != nil {
		t.Fatal(err)
	}
	plan := mustCompileAutomation(t, nil, doc)
	if rooms := plan.Steps[0].Payload.(automationVolumeSet).Rooms; len(rooms) != 1 || rooms[0] != "null" {
		t.Fatalf("rooms=%q", rooms)
	}
}
