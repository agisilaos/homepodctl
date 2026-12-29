package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func BenchmarkOfflineArguments(b *testing.B) {
	rooms := make([]string, 128)
	for i := range rooms {
		rooms[i] = fmt.Sprintf("Room %d", i)
	}
	plan := []string{"plan", "out", "set"}
	for _, room := range rooms {
		plan = append(plan, "--room", room)
	}
	for _, tc := range []struct {
		name string
		args []string
		json bool
	}{
		{"play", strings.Fields("play --playlist Mix --room Office --volume 10 --dry-run"), false},
		{"config", append([]string{"config", "set", "defaults.rooms"}, rooms...), false},
		{"plan", plan, false},
		{"json", strings.Fields("play --playlist Mix --room Office --json"), true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				if wantsJSONErrors(tc.args) != tc.json || wantsOfflineHelp(tc.args[0], tc.args[1:]) {
					b.Fatal("unexpected flag intent")
				}
			}
		})
	}
	b.Run("no_flags", func(b *testing.B) {
		for b.Loop() {
			flags, pos, help, err := parseCommandArgs("status", nil)
			if err != nil || help || len(pos) != 0 || len(flags.kv) != 0 {
				b.Fatal("unexpected parse result")
			}
		}
	})
}

// Exercise ownership checks when the quick scan finds a possible flag.
func BenchmarkOfflineFlagValues(b *testing.B) {
	for _, tc := range []struct {
		name       string
		args       []string
		help, json bool
	}{
		{"literal_tail", []string{"config", "set", "defaults.rooms", "Office", "--", "--help", "--json"}, false, false},
		{"room_value", []string{"play", "--playlist", "Mix", "--room", "--json"}, false, false},
		{"help_after_value", []string{"play", "--playlist", "--help", "-h"}, true, false},
		{"plan_json", []string{"plan", "out", "set", "--room", "--json", "--json"}, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				if wantsOfflineHelp(tc.args[0], tc.args[1:]) != tc.help || wantsJSONErrors(tc.args) != tc.json {
					b.Fatal("unexpected flag intent")
				}
			}
		})
	}
}

func BenchmarkOfflineConfig(b *testing.B) {
	cfg := &native.Config{
		Defaults: native.DefaultsConfig{Backend: "airplay", Rooms: []string{"Office", "Kitchen"}},
		Aliases:  make(map[string]native.Alias),
		Native:   native.NativeConfig{Playlists: make(map[string]map[string]string), VolumeShortcuts: make(map[string]map[string]string)},
	}
	for i := range 1000 {
		name := fmt.Sprintf("Long playlist label %04d", i)
		cfg.Aliases[name] = native.Alias{Playlist: name}
	}
	for i := range 32 {
		room := fmt.Sprintf("Zone %02d", i)
		cfg.Native.Playlists[room] = map[string]string{}
		cfg.Native.VolumeShortcuts[room] = map[string]string{}
		for j := range 100 {
			cfg.Native.Playlists[room][fmt.Sprintf("Mix %d", j)] = "Play"
			cfg.Native.VolumeShortcuts[room][fmt.Sprint(j)] = "Level"
		}
	}
	b.Run("validate", func(b *testing.B) {
		for b.Loop() {
			if issues := validateConfigValues(cfg); len(issues) > 0 {
				b.Fatal(issues)
			}
		}
	})
	b.Run("aliases", func(b *testing.B) {
		for b.Loop() {
			if rows := buildAliasRows(cfg); len(rows) != len(cfg.Aliases) {
				b.Fatal(len(rows))
			}
		}
	})
	for _, backend := range []string{"airplay", "native"} {
		b.Run(backend, func(b *testing.B) {
			doc := &automationFile{Version: "1", Name: "fixture", Defaults: automationDefaults{Backend: backend, Rooms: automationRooms{"Zone 01"}}, Steps: []automationStep{{Type: "play", Query: "Mix 2"}, {Type: "volume.set", Value: intPtr(25)}}}
			for b.Loop() {
				plan, err := compileAutomationPlan(cfg, doc)
				if err != nil || len(plan.Steps) != 2 {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkOfflineCompletion(b *testing.B) {
	var values completionValues
	for i := range 500 {
		values.aliases = append(values.aliases, fmt.Sprintf("alias-%03d", i))
		values.playlists = append(values.playlists, fmt.Sprintf("Today's mix %03d", i))
	}
	b.Run("vocabulary", func(b *testing.B) {
		for b.Loop() {
			if v := newCompletionVocabulary(values); len(v.groups["inline:--playlist"]) != len(values.playlists) {
				b.Fatal("missing candidates")
			}
		}
	})
	for _, shell := range []string{"bash", "zsh", "fish"} {
		b.Run(shell, func(b *testing.B) {
			for b.Loop() {
				if script, err := renderCompletion(shell, values); err != nil || len(script) == 0 {
					b.Fatal(err)
				}
			}
		})
	}
}
