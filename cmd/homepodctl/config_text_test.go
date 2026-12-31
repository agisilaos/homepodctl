package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func requireCommandError(t *testing.T, got cliResult, status int, code string, parts ...string) {
	t.Helper()
	var reply jsonErrorResponse
	if got.ExitCode != status || got.Stdout != "" || json.Unmarshal([]byte(got.Stderr), &reply) != nil || reply.OK || reply.Error.Code != code || reply.Error.ExitCode != status || strings.Contains(got.Stderr, "PRIVATE") {
		t.Fatalf("want %s with exit %d: %+v", code, status, got)
	}
	for _, part := range parts {
		if !strings.Contains(reply.Error.Message, part) {
			t.Errorf("missing %q in %q", part, reply.Error.Message)
		}
	}
}

func fixtureConfigPath(t *testing.T, cli *cliHarness) string {
	t.Helper()
	got := cli.run(t, "config", "validate", "--json")
	var report configValidateResult
	if got.ExitCode != 0 || json.Unmarshal([]byte(got.Stdout), &report) != nil || !report.OK {
		t.Fatal(got)
	}
	if rel, err := filepath.Rel(cli.home, report.Path); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("path outside test home: %q", report.Path)
	}
	return report.Path
}

func TestCorruptConfigCommands(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	path := fixtureConfigPath(t, cli)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const raw = "{\r\n\"aliases\":{\"mix\":{\"playlist\":\"月\xffPRIVATE\"}}}"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"config", "validate"}, {"config", "get", "aliases.mix.playlist"}, {"aliases"}, {"setup", "--room", "Den", "--no-input"}, {"play", "Focus", "--dry-run"},
		{"automation", "plan", "-f", "missing"}, {"automation", "run", "-f", "missing"},
	} {
		requireCommandError(t, cli.run(t, append(args, "--json")...), 3, "CONFIG_ERROR", path, "invalid UTF-8", "line 2, byte column")
	}
	requireCommandError(t, cli.run(t, "plan", "run", "mix", "--json"), 1, "GENERIC_ERROR", "CONFIG_ERROR", "exit 3", path, "invalid UTF-8")
	if got := cli.run(t, "config", "set", "defaults.volume", "34"); got.ExitCode != 3 || got.Stdout != "" || !strings.Contains(got.Stderr, "invalid UTF-8") {
		t.Fatal(got)
	}
	if got := cli.run(t, "config-init"); got.ExitCode != 0 || !strings.Contains(got.Stdout, "unchanged: "+path) {
		t.Fatal(got)
	}
	dst := filepath.Join(cli.home, "existing.bash")
	if err := os.WriteFile(dst, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := cli.run(t, "completion", "install", "bash", "--path", dst); got.ExitCode != 3 || got.Stdout != "" {
		t.Fatal(got)
	}
	for file, want := range map[string]string{path: raw, dst: "existing"} {
		if b, err := os.ReadFile(file); err != nil || string(b) != want {
			t.Fatalf("changed %q: %v", file, err)
		}
	}
	const valid = "version: \"1\"\nname: test\nsteps: [{type: transport, action: stop}]"
	if got := cli.runInput(t, valid, "automation", "validate", "-f", "-", "--json"); got.ExitCode != 0 || got.Stderr != "" {
		t.Fatal(got)
	}
}

func TestInvalidConfigArgument(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	path := fixtureConfigPath(t, cli)
	for _, key := range []string{"--room", "--playlist-id"} {
		requireCommandError(t, cli.run(t, "setup", key, "PRIVATE\xff", "--no-input", "--json"), 2, "USAGE_ERROR", key, "UTF-8")
	}
	if got := cli.run(t, "config", "set", "defaults.rooms", "PRIVATE\xff"); got.ExitCode != 3 || got.Stdout != "" || !strings.Contains(got.Stderr, "UTF-8") || strings.Contains(got.Stderr, "PRIVATE") {
		t.Fatal(got)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected config: %v", err)
	}
}

func TestLiteralReplacementCharacter(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	const name = "Night�月"
	for _, args := range [][]string{{"aliases.mix.playlist", name}, {"defaults.volume", "25"}} {
		if got := cli.run(t, append([]string{"config", "set"}, args...)...); got.ExitCode != 0 {
			t.Fatal(got)
		}
	}
	if got := cli.run(t, "config", "get", "aliases.mix.playlist"); got.ExitCode != 0 || got.Stdout != name+"\n" {
		t.Fatal(got)
	}
	dst := filepath.Join(cli.home, "generated.bash")
	if got := cli.run(t, "completion", "install", "bash", "--path", dst); got.ExitCode != 0 {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(dst); err != nil || !strings.Contains(string(b), name) {
		t.Fatalf("lost playlist: %v", err)
	}
}
