package main

import (
	"os"
	"strings"
	"testing"
)

func TestFocusedHelpBeforeConfigAndBackend(t *testing.T) {
	cli, path := brokenConfigCLI(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
	for _, command := range []string{"doctor", "tui", "config-init", "completion", "completion install", "aliases", "schema",
		"pause", "stop", "next", "prev", "config", "config validate", "config get", "config set", "automation", "automation run", "automation validate", "automation plan", "automation init", "out", "out list", "out set"} {
		words := strings.Fields(command)
		topic := cli.run(t, "help", words[0])
		if topic.ExitCode != 0 || topic.Stderr != "" || !strings.Contains(topic.Stdout, "homepodctl "+words[0]) {
			t.Errorf("%s missing topic: %+v", command, topic)
			continue
		}
		for _, flag := range []string{"--help", "-h"} {
			if result := cli.run(t, append(words, flag)...); result != topic {
				t.Errorf("%s %s: exit=%d stderr=%s", command, flag, result.ExitCode, result.Stderr)
			}
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{broken" {
		t.Fatalf("help changed config: %q, %v", b, err)
	}
}

func TestNestedHelpArgumentOwnership(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"out", "set", "--room", "--help", "--dry-run"}, `rooms=["--help"]`},
		{[]string{"out", "set", "--dry-run", "--", "-h"}, `rooms=["-h"]`},
		{[]string{"automation", "init", "--preset", "focus", "--name", "--help", "--json"}, `"name": "--help"`},
		{[]string{"config", "set", "defaults.rooms", "--help"}, "Updated"},
		{[]string{"config", "get", "defaults.rooms"}, "--help"},
	} {
		got := cli.run(t, tc.args...)
		if got.ExitCode != 0 || !strings.Contains(got.Stdout, tc.want) {
			t.Errorf("%v: %+v", tc.args, got)
		}
	}
	for _, args := range [][]string{{"out", "invalid", "--help"}, {"config", "missing", "-h"}, {"automation", "unknown", "-h"}, {"config", "get", "--bad", "--help"}} {
		if got := cli.run(t, args...); got.ExitCode != exitUsage {
			t.Errorf("%v: %+v", args, got)
		}
	}
}
