package main

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestFlagIntentAcrossCommands(t *testing.T) {
	commands := append(sortedKeys(commandFlagSpecs), sortedKeys(commandFlagAliases)...)
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			words := strings.Fields(command)
			root := words[0]
			if !hasOfflineHelp(root) {
				return
			}
			help := func(args ...string) bool {
				return wantsOfflineHelp(root, slices.Concat(words[1:], args))
			}
			if help("--", "--help") || help("--", "-h") {
				t.Error("interpreted literal tail as help")
			}
			for name, kind := range flagsForCommand(command).flags {
				if kind != valueFlag {
					continue
				}
				flag := "--" + name
				if name == "f" {
					flag = "-f"
				}
				for _, token := range []string{"-h", "--help"} {
					if help(flag, token) {
						t.Errorf("%s took %s as help", flag, token)
					}
					if name != "f" && help(flag+"="+token) {
						t.Errorf("%s=%s triggered help", flag, token)
					}
					if !help(flag, token, "--help") {
						t.Errorf("%s %s swallowed a later help request", flag, token)
					}
				}
				args := slices.Concat(words, []string{flag, "--json"})
				if wantsJSONErrors(args) || !wantsJSONErrors(append(args, "--json")) {
					t.Errorf("%s: wrong JSON intent for a flag-like value", flag)
				}
			}
		})
	}
}

func TestJSONFlagIntentOverrides(t *testing.T) {
	for _, args := range [][]string{
		{"config", "get", "--json", "defaults.rooms", "--json", "no"},
		{"devices", "-json=t", "-json=f"},
		{"plan", "out", "set", "--room", "--json", "--", "--json"},
		{"plan", "automation", "run", "--file", "--json", "--json=false"},
		{"config", "set", "defaults.rooms", "-json=t"},
	} {
		if wantsJSONErrors(args) {
			t.Errorf("unexpected JSON error mode: %q", args)
		}
	}
	if !wantsJSONErrors([]string{"config", "set", "-json=t", "defaults.rooms", "x"}) {
		t.Error("legacy unsupported option lost JSON intent")
	}
	if wantsJSONErrors([]string{"tui", "-json=t"}) {
		t.Error("nonlegacy syntax accepted a legacy spelling")
	}
}

func TestConfigLiteralTailOwnership(t *testing.T) {
	args := []string{"defaults.rooms", "-h", "--json", "--", "Office"}
	_, pos, help, err := parseCommandArgs("config set", args)
	if err != nil || help || !slices.Equal(pos, args) || wantsOfflineHelp("config", append([]string{"set"}, args...)) {
		t.Fatalf("literal tail: %q, %v", pos, err)
	}
	pos[1] = "changed"
	if args[1] != "-h" {
		t.Fatal("parsed positionals alias caller storage")
	}
}

func TestSchemaIndexOwnership(t *testing.T) {
	want := schemaNames()
	if len(want) == 0 {
		t.Fatal("empty schema registry")
	}
	names := schemaNames()
	names[0] = "changed"
	var readers sync.WaitGroup
	for range 12 {
		readers.Go(func() {
			if got := schemaNames(); !slices.Equal(got, want) {
				t.Errorf("schema names changed: %q", got)
			}
		})
	}
	readers.Wait()
}
