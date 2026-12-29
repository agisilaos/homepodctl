package main

import (
	"strings"
	"testing"
)

func TestAutomationRejectsPlayRoomListsBeforeExecution(t *testing.T) {
	cli := newCLIHarness(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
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
	cli := newCLIHarness(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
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
