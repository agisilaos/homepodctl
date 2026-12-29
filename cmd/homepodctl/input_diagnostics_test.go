package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func checkInputFailure(t *testing.T, got cliResult, code string, fragments ...string) {
	t.Helper()
	var reply jsonErrorResponse
	if got.ExitCode != exitConfig || got.Stdout != "" || json.Unmarshal([]byte(got.Stderr), &reply) != nil || reply.OK || reply.Error.Code != code || reply.Error.ExitCode != exitConfig {
		t.Fatalf("unexpected failure response: %+v", got)
	}
	for _, part := range fragments {
		if !strings.Contains(reply.Error.Message, part) {
			t.Errorf("missing %q in %q", part, reply.Error.Message)
		}
	}
}

func TestConfigInputLocations(t *testing.T) {
	cli, path := brokenConfigCLI(t)
	checkInputFailure(t, cli.run(t, "config", "validate", "--json"), "CONFIG_ERROR", path, "line 1, byte column 2")
	if err := os.WriteFile(path, []byte("{\n  \"aliases\":{\"x\":{\n  \"shuffle\": 2}}}"), 0600); err != nil {
		t.Fatal(err)
	}
	got := cli.run(t, "config", "validate")
	if got.ExitCode != exitConfig || got.Stdout != "" || !strings.Contains(got.Stderr, "shuffle") || !strings.Contains(got.Stderr, "line 3, byte column 14") {
		t.Errorf("nested field error: %+v", got)
	}
}

func TestAutomationInputLocations(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	validate := func(path, input string, want ...string) {
		t.Helper()
		checkInputFailure(t, cli.runInput(t, input, "automation", "validate", "-f", path, "--json"), "AUTOMATION_VALIDATION_ERROR", want...)
	}
	validate("-", "\r\n\n  { !}", "stdin", "invalid automation JSON", "line 3, byte column 5")
	validate("-", "\n\n  name: value\nsteps: broken", "stdin", "invalid automation YAML", "line 4")
	validate("-", " \n", "stdin", "automation file is empty")
	path := filepath.Join(t.TempDir(), "morning mix.json")
	if err := os.WriteFile(path, []byte("\n   {\n \"name\": 24}"), 0600); err != nil {
		t.Fatal(err)
	}
	validate(path, "", path, "name", "line 3, byte column 11")
	if err := os.WriteFile(path, []byte("name: ["), 0600); err != nil {
		t.Fatal(err)
	}
	validate(path, "", path, "invalid automation YAML")
}

func TestConfigPathRecovery(t *testing.T) {
	cfg := &native.Config{Aliases: map[string]native.Alias{"mix": {}}}
	for _, tc := range []struct{ key, hint string }{
		{"other", "homepodctl help config"},
		{"defaults.vol", "volume"},
		{"aliases.mix.song", "playlistId"},
		{"aliases.rock.pop.volume", "config.json"},
		{"native.volumeShortcuts", "<room>.<0-100>"},
		{"native.playlists.A.B.C", "config.json"},
	} {
		_, read := getConfigPathValue(cfg, tc.key)
		write := setConfigPathValue(cfg, tc.key, []string{"5"})
		for _, err := range []error{read, write} {
			if err == nil || classifyExitCode(err) != exitUsage || !strings.Contains(err.Error(), tc.hint) {
				t.Errorf("%s: want %q, got %v", tc.key, tc.hint, err)
			}
		}
	}
	_, err := getConfigPathValue(cfg, "aliases.missing.rooms")
	if err == nil || !strings.Contains(err.Error(), "homepodctl aliases") {
		t.Errorf("missing alias: %v", err)
	}
}

func TestConfigBadPathDoesNotSave(t *testing.T) {
	cli, path := brokenConfigCLI(t)
	const initial = "{\n  \"aliases\": {}\n}\n"
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	got := cli.run(t, "config", "set", "aliases.rock.pop.volume", "10")
	if got.ExitCode != exitUsage || !strings.Contains(got.Stderr, "config.json") {
		t.Errorf("bad path: %+v", got)
	}
	if saved, err := os.ReadFile(path); err != nil || string(saved) != initial {
		t.Errorf("saved %s, error %v", saved, err)
	}
}

func TestStoredSettingTypes(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, setting := range [][2]string{{"volume", "0"}, {"shuffle", "false"}} {
		if got := cli.run(t, "config", "set", "aliases.mix."+setting[0], setting[1]); got.ExitCode != 0 {
			t.Fatal(got)
		}
	}
	for _, tc := range []struct{ key, raw string }{
		{"defaults.shuffle", "false"}, {"defaults.volume", "null"}, {"aliases.mix.backend", `""`}, {"aliases.mix.shuffle", "false"}, {"aliases.mix.volume", "0"},
	} {
		got := cli.run(t, "config", "get", tc.key, "--json")
		var result struct{ Value json.RawMessage }
		if got.ExitCode != 0 || json.Unmarshal([]byte(got.Stdout), &result) != nil || string(result.Value) != tc.raw {
			t.Errorf("%s: want %s, got %+v", tc.key, tc.raw, got)
		}
	}
}

func TestCommandRecoveryHints(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{[]string{"config", "oops"}, "validate, get or set"},
		{[]string{"automation", "oops"}, "run, validate, plan or init"},
		{[]string{"automation", "validate"}, "-f - for stdin"},
	} {
		if got := cli.run(t, tc.args...); got.ExitCode != exitUsage || !strings.Contains(got.Stderr, tc.hint) {
			t.Errorf("%v: %+v", tc.args, got)
		}
	}
}
