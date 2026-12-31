package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/native"
)

func configSnapshot(t *testing.T, cfg *native.Config) []byte {
	t.Helper()
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func checkConfigEdit(t *testing.T, cfg *native.Config, key string, values []string, want any, reject bool) {
	t.Helper()
	before := configSnapshot(t, cfg)
	err := setConfigPathValue(cfg, key, values)
	after := configSnapshot(t, cfg)
	if reject {
		if err == nil || !bytes.Equal(before, after) {
			t.Fatalf("expected atomic rejection of %q %q: %v, %s -> %s", key, values, err, before, after)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var saved native.Config
	if err := json.Unmarshal(after, &saved); err != nil {
		t.Fatal(err)
	}
	for _, src := range []*native.Config{cfg, &saved} {
		got, err := getConfigPathValue(src, key)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s after %s: got %#v (%v), want %#v", key, after, got, err, want)
		}
		if rooms, ok := got.([]string); ok && len(rooms) > 0 {
			rooms[0] += "!"
			again, err := getConfigPathValue(src, key)
			if err != nil || !reflect.DeepEqual(again, want) {
				t.Fatalf("room getter exposed stored slice: %v %v", again, err)
			}
		}
	}
}

func FuzzConfigAlias(f *testing.F) {
	f.Add(" \t月 🎵 ", "A.B", "--json")
	f.Add("", " ", "Kitchen")
	f.Add("null", "Room", "\n")
	f.Fuzz(func(t *testing.T, text, room, other string) {
		if !utf8.ValidString(text) || !utf8.ValidString(room) || !utf8.ValidString(other) {
			return
		}
		cfg := &native.Config{Aliases: map[string]native.Alias{"mix": {Playlist: "old", Rooms: []string{"Study"}}}}
		checkConfigEdit(t, cfg, "aliases.mix.playlist", []string{text}, strings.TrimSpace(text), false)
		rooms := []string{strings.TrimSpace(room), strings.TrimSpace(other)}
		for _, key := range []string{"defaults.rooms", "aliases.mix.rooms"} {
			checkConfigEdit(t, cfg, key, []string{room, other}, rooms, slices.Contains(rooms, ""))
		}
		checkConfigEdit(t, cfg, "aliases.mix.shortcut", []string{text, other}, nil, true)
	})
}

func TestOptionalConfigEdits(t *testing.T) {
	cfg := &native.Config{}
	for _, tc := range []struct {
		field, value string
		want         any
		reject       bool
	}{
		{"volume", "0", 0, false}, {"volume", "101", nil, true}, {"volume", "null", nil, false},
		{"shuffle", "false", false, false}, {"shuffle", "invalid", nil, true}, {"shuffle", "null", nil, false},
	} {
		checkConfigEdit(t, cfg, "aliases.mix."+tc.field, []string{tc.value}, tc.want, tc.reject)
	}
}

func FuzzConfigMapping(f *testing.F) {
	f.Add("Den", "夜曲", " Run now ")
	f.Add("Room.A", "Mix", "Go")
	f.Add(" ", "Morning", "Go")
	f.Add("Study", "Mix", "\t")
	f.Fuzz(func(t *testing.T, room, playlist, shortcut string) {
		if !utf8.ValidString(room) || !utf8.ValidString(playlist) || !utf8.ValidString(shortcut) {
			return
		}
		key := "native.playlists." + room + "." + playlist
		room, playlist, shortcut = strings.TrimSpace(room), strings.TrimSpace(playlist), strings.TrimSpace(shortcut)
		cfg := &native.Config{}
		if room == "" || playlist == "" || shortcut == "" || strings.Contains(room, ".") || strings.Contains(playlist, ".") {
			checkConfigEdit(t, cfg, key, []string{shortcut}, nil, true)
			if cfg.Native.Playlists != nil || cfg.Native.VolumeShortcuts != nil {
				t.Fatal("failed edit allocated maps")
			}
			return
		}
		cfg.Native.Playlists = map[string]map[string]string{room: {playlist + "!": "Keep"}, room + "!": {playlist: "Other"}}
		checkConfigEdit(t, cfg, key, []string{" " + shortcut + "\t"}, shortcut, false)
		want := map[string]map[string]string{room: {playlist: shortcut, playlist + "!": "Keep"}, room + "!": {playlist: "Other"}}
		if !reflect.DeepEqual(cfg.Native.Playlists, want) {
			t.Fatalf("mapping changed siblings: %+v", cfg)
		}
	})
}
