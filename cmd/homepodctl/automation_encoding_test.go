package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoutineEncoding(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	const prefix = "\r\n\u2003{\"version\":\"1\",\"name\":\"月\",\"steps\":[{\"type\":\"transport\",\"action\":\"stop\"},{\"type\":\"play\",\"query\":\"�"
	const suffix = "\"}]}"
	corrupt := prefix + "\xffPRIVATE" + suffix
	location := fmt.Sprintf("invalid UTF-8 (line 2, byte column %d)", len(prefix)-1)
	path := filepath.Join(t.TempDir(), "Night 月.json")
	if err := os.WriteFile(path, []byte(corrupt), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"automation", "validate"}, {"automation", "plan"}, {"automation", "run"}, {"--quiet", "automation", "run"}} {
		requireCommandError(t, cli.runInput(t, corrupt, append(args, "-f", "-", "--json")...), 3, "AUTOMATION_VALIDATION_ERROR", "stdin", location)
	}
	requireCommandError(t, cli.run(t, "automation", "plan", "-f", path, "--json"), 3, "AUTOMATION_VALIDATION_ERROR", path, location)
	requireCommandError(t, cli.runInput(t, corrupt, "plan", "automation", "run", "-f", "-", "--json"), 1, "GENERIC_ERROR", "AUTOMATION_VALIDATION_ERROR", "exit 3", location)
	for _, args := range [][]string{{"validate"}, {"plan"}, {"run", "--dry-run"}} {
		argv := append([]string{"automation"}, args...)
		got := cli.runInput(t, prefix+"\\u03c0"+suffix, append(argv, "-f", "-", "--json")...)
		var result struct {
			Steps []struct{ Input, Resolved automationStep }
		}
		if got.ExitCode != 0 || got.Stderr != "" || json.Unmarshal([]byte(got.Stdout), &result) != nil || len(result.Steps) != 2 || result.Steps[1].Input.Query != "�π" || result.Steps[1].Resolved.Query != "�π" {
			t.Fatal(got)
		}
	}
}

func TestRoutineNameEncoding(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	args := []string{"automation", "init", "--preset", "morning", "--name", "PRIVATE\xff"}
	requireCommandError(t, cli.run(t, append(args, "--json")...), 2, "USAGE_ERROR", "--name", "UTF-8")
	if got := cli.run(t, args...); got.ExitCode != 2 || got.Stdout != "" || !strings.Contains(got.Stderr, "UTF-8") {
		t.Fatal(got)
	}
	args[len(args)-1] = "月�"
	got := cli.run(t, args...)
	doc, err := parseAutomationBytes([]byte(got.Stdout))
	if got.ExitCode != 0 || err != nil || doc.Name != "月�" {
		t.Fatal(got, err)
	}
}
