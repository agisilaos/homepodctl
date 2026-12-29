package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func TestConfigValidationPathOrder(t *testing.T) {
	cfg := &native.Config{
		Defaults: native.DefaultsConfig{Rooms: []string{" A ", "\t"}},
		Aliases:  map[string]native.Alias{"z": {Rooms: []string{"", "Z", " "}}, "": {Rooms: []string{""}}, "a.b": {Rooms: []string{"  "}}},
		Native: native.NativeConfig{
			Playlists:       map[string]map[string]string{"Y": {"C": "", "B": " "}, "A": {"Mix": " "}},
			VolumeShortcuts: map[string]map[string]string{"Z": {"110": "", "20": " "}},
		},
	}
	want := []string{
		"defaults.rooms[1] must be non-empty",
		"aliases key must be non-empty",
		"aliases..rooms[0] must be non-empty",
		"aliases.a.b.rooms[0] must be non-empty",
		"aliases.z.rooms[0] must be non-empty",
		"aliases.z.rooms[2] must be non-empty",
		"native.playlists.A.Mix shortcut must be non-empty",
		"native.playlists.Y.B shortcut must be non-empty",
		"native.playlists.Y.C shortcut must be non-empty",
		"native.volumeShortcuts.Z.110 key must be 0..100",
		"native.volumeShortcuts.Z.110 shortcut must be non-empty",
		"native.volumeShortcuts.Z.20 shortcut must be non-empty",
	}
	before, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if got := validateConfigValues(cfg); !slices.Equal(got, want) {
			t.Fatalf("issues %q, want %q", got, want)
		}
		rows := buildAliasRows(cfg)
		if len(rows) != 3 || rows[0].Name != "" || rows[1].Name != "a.b" || rows[2].Name != "z" || rows[1].Rooms[0] != "  " {
			t.Fatalf("rows: %+v", rows)
		}
	}
	after, err := json.Marshal(cfg)
	if err != nil || string(before) != string(after) {
		t.Fatalf("input changed: %s vs %s (%v)", before, after, err)
	}
}

func TestAliasRowRoomOwnership(t *testing.T) {
	cfg := &native.Config{Defaults: native.DefaultsConfig{Rooms: []string{" A "}}, Aliases: map[string]native.Alias{"x": {}, "y": {}, "z": {Rooms: []string{" Z "}}}}
	rows := buildAliasRows(cfg)
	rows[0].Rooms[0] = "changed"
	rows[2].Rooms[0] = "changed"
	if rows[1].Rooms[0] != " A " || cfg.Defaults.Rooms[0] != " A " || cfg.Aliases["z"].Rooms[0] != " Z " {
		t.Fatalf("aliased rooms: %+v %+v", cfg, rows)
	}
}

func TestAliasesJSONEmpty(t *testing.T) {
	for _, cfg := range []*native.Config{{}, {Aliases: map[string]native.Alias{}}} {
		out := captureStdout(t, func() { cmdAliases(cfg, []string{"--json"}) })
		if strings.TrimSpace(out) != "[]" {
			t.Fatalf("empty aliases: %q", out)
		}
	}
}
