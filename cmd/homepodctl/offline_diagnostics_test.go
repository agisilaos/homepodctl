package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func brokenConfigCLI(t *testing.T) (*cliHarness, string) {
	t.Helper()
	cli := newCLIHarness(t)
	path := filepath.Join(cli.home, "Library", "Application Support", "homepodctl", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	return cli, path
}

func TestOfflineAutomationWithMalformedConfig(t *testing.T) {
	cli, _ := brokenConfigCLI(t)
	cli.env = append(cli.env, "PATH="+t.TempDir())
	init := cli.run(t, "automation", "init", "--preset", "reset", "--json")
	var preset automationInitResult
	if init.ExitCode != 0 || json.Unmarshal([]byte(init.Stdout), &preset) != nil || preset.Content == "" {
		t.Errorf("init: %+v", init)
	}
	const input = "version: \"1\"\nname: test\nsteps: [{type: transport, action: stop}]"
	for _, mode := range []string{"validate", "plan", "run"} {
		got := cli.runInput(t, input, "automation", mode, "-f", "-", "--json")
		if mode == "validate" {
			var result struct {
				OK   bool
				Mode string
			}
			if got.ExitCode != 0 || json.Unmarshal([]byte(got.Stdout), &result) != nil || !result.OK || result.Mode != mode {
				t.Errorf("validate: %+v", got)
			}
		} else if got.ExitCode != exitConfig || got.Stdout != "" || !strings.Contains(got.Stderr, "CONFIG_ERROR") {
			t.Errorf("%s: %+v", mode, got)
		}
	}
}

func TestOutputDiscoveryWithMalformedConfig(t *testing.T) {
	cli, _ := brokenConfigCLI(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte("#!/bin/sh\necho '[]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cli.env = append(cli.env, "PATH="+dir)
	devices := cli.run(t, "devices", "--json")
	list := cli.run(t, "out", "list", "--json")
	if devices.ExitCode != 0 || strings.TrimSpace(devices.Stdout) != "[]" || list != devices {
		t.Fatalf("devices=%+v list=%+v", devices, list)
	}
	set := cli.run(t, "out", "set", "--room", "Kitchen", "--dry-run", "--json")
	if set.ExitCode != exitConfig || set.Stdout != "" {
		t.Fatalf("set: %+v", set)
	}
}

func TestDanglingConfigLinkIsNotMissing(t *testing.T) {
	cli := newCLIHarness(t)
	path := filepath.Join(cli.home, "Library", "Application Support", "homepodctl", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cli.home, "missing"), path); err != nil {
		t.Fatal(err)
	}
	got := cli.run(t, "aliases")
	if got.ExitCode != 0 || strings.Contains(got.Stdout, "config-init") {
		t.Fatalf("config-init cannot write through a symlink: %+v", got)
	}
}

func TestConfigInitReportsExistingFile(t *testing.T) {
	cli, path := brokenConfigCLI(t)
	got := cli.run(t, "config-init")
	if got.ExitCode != 0 || !strings.Contains(got.Stdout, "unchanged") || !strings.Contains(got.Stdout, path) {
		t.Errorf("config-init: %+v", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{broken" {
		t.Fatalf("config changed: %q, %v", data, err)
	}
}

func TestActionableUsageErrors(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"schema", "no-such-schema"}, strings.Join(schemaNames(), ", ")},
		{[]string{"automation", "init"}, strings.Join(automationPresetNames(), ", ")},
		{[]string{"vol"}, "usage: homepodctl vol"},
		{[]string{"volume", "--value=-1"}, "volume must be 0-100"},
		{[]string{"status", "--watch", "  "}, "invalid --watch"},
		{[]string{"tui", "--refresh", ""}, "invalid --refresh"},
	} {
		got := cli.run(t, tc.args...)
		if got.ExitCode != exitUsage || got.Stdout != "" || !strings.Contains(got.Stderr, tc.want) {
			t.Errorf("%v: %+v", tc.args, got)
		}
	}
	if got := cli.run(t, "volume", "0", "Kitchen", "--dry-run"); got.ExitCode != 0 || !strings.Contains(got.Stdout, "volume=0") {
		t.Errorf("zero volume: %+v", got)
	}
}

func TestHumanAutomationDistinguishesFailedAndSkipped(t *testing.T) {
	result := automationCommandResult{Name: "test", Mode: "run", Steps: []automationStepResult{
		{Index: 0, Type: "play", Error: "private backend detail"},
		{Index: 1, Type: "transport", Skipped: true, Error: "skipped due to previous step failure"},
	}}
	out := captureStdout(t, func() { emitAutomationResult(result, false) })
	if !strings.Contains(out, "steps[0].error") || !strings.Contains(out, "skipped=true") || strings.Contains(out, "private backend detail") {
		t.Fatalf("output: %s", out)
	}
}

func TestMissingSubcommandBeforeConfig(t *testing.T) {
	cli, _ := brokenConfigCLI(t)
	for _, cmd := range []string{"automation", "out"} {
		got := cli.run(t, cmd)
		if got.ExitCode != exitUsage || !strings.Contains(got.Stderr, "usage: homepodctl "+cmd) {
			t.Errorf("%s: %+v", cmd, got)
		}
	}
}
