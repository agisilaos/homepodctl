package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A custom osascript also keeps Music reads on the fixture path. An empty
// PATH alone still allows the native Music reader to run.
func newOfflineRoomCLI(t *testing.T) *cliHarness {
	t.Helper()
	cli := newCLIHarness(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	for _, name := range []string{"osascript", "shortcuts"} {
		script := "#!/bin/sh\necho called >> \"$HOMEPODCTL_TEST_BACKEND_LOG\"\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	cli.env = append(cli.env, "PATH="+dir, "HOMEPODCTL_TEST_BACKEND_LOG="+log)
	t.Cleanup(func() {
		if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected no backend calls, log stat error = %v", err)
		}
	})
	return cli
}

func TestAutomationRejectsPlayRoomListsBeforeExecution(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, input := range []string{
		"version: \"1\"\nname: test\nsteps: [{type: transport, action: stop}, {type: play, query: Focus, rooms: [Office]}]",
		`{"version":"1","name":"test","steps":[{"type":"transport","action":"stop"},{"type":"play","playlistId":"A","rooms":[]}]}`,
	} {
		for _, args := range [][]string{{"validate"}, {"plan"}, {"run", "--dry-run"}, {"run"}} {
			argv := append([]string{"automation"}, args...)
			got := cli.runInput(t, input, append(argv, "-f", "-", "--json")...)
			if got.ExitCode != exitConfig || got.Stdout != "" || !strings.Contains(got.Stderr, "steps[1].rooms") || !strings.Contains(got.Stderr, "defaults.rooms") {
				t.Errorf("%v: %+v", args, got)
			}
		}
	}
}

func TestNativeVolumeRequiresConcreteRooms(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, rooms := range [][]string{nil, {""}, {"--room", "  "}, {"Kitchen", " "}} {
		for _, dry := range []string{"--dry-run", "--dry-run=false"} {
			args := append([]string{"vol", "25", "--backend", "native", "--json", dry}, rooms...)
			got := cli.run(t, args...)
			if got.ExitCode != exitUsage || got.Stdout != "" || !strings.Contains(got.Stderr, "defaults.rooms") {
				t.Errorf("%q: %+v", args, got)
			}
		}
	}
}
