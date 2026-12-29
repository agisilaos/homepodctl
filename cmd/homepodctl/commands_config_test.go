package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestConfigValidationOrder(t *testing.T) {
	cfg := &native.Config{
		Defaults: native.DefaultsConfig{Backend: "bad", Volume: intPtr(120), Rooms: []string{"A", " "}},
		Aliases:  map[string]native.Alias{" ": {}, "z": {Rooms: []string{""}}, "a": {Backend: "bad", Volume: intPtr(-1)}},
		Native:   native.NativeConfig{Playlists: map[string]map[string]string{"": {}, "Room": {"Z": "", " ": "x", "A": ""}}, VolumeShortcuts: map[string]map[string]string{"": {}, "Room": {"200": "", "-1": "x"}}},
	}
	want := []string{
		"defaults.backend must be airplay|native, got \"bad\"",
		"defaults.volume must be 0..100, got 120",
		"defaults.rooms[1] must be non-empty",
		"aliases key must be non-empty",
		"aliases.a.backend must be airplay|native, got \"bad\"",
		"aliases.a.volume must be 0..100, got -1",
		"aliases.z.rooms[0] must be non-empty",
		"native.playlists room key must be non-empty",
		"native.playlists.Room playlist key must be non-empty",
		"native.playlists.Room.A shortcut must be non-empty",
		"native.playlists.Room.Z shortcut must be non-empty",
		"native.volumeShortcuts room key must be non-empty",
		"native.volumeShortcuts.Room.-1 key must be 0..100",
		"native.volumeShortcuts.Room.200 key must be 0..100",
		"native.volumeShortcuts.Room.200 shortcut must be non-empty",
	}
	for range 10 {
		if got := validateConfigValues(cfg); !reflect.DeepEqual(got, want) {
			t.Fatalf("validation issues in order:\n%s", strings.Join(got, "\n"))
		}
	}
}

func TestRejectedConfigEditsPreserveState(t *testing.T) {
	for _, tc := range []struct {
		key    string
		values []string
	}{
		{"aliases.a.unknown", []string{"x"}}, {"aliases.a.backend", []string{" "}}, {"aliases.a.playlist", []string{"a", "b"}}, {"aliases.a.playlistId", nil}, {"aliases.a.shortcut", nil},
		{"aliases.a.rooms", []string{"New", " "}}, {"aliases.a.shuffle", []string{"maybe"}}, {"aliases.a.volume", []string{"101"}},
		{"defaults.volume", []string{"NULL"}}, {"defaults.rooms", []string{"New", " "}}, {"defaults.shuffle", []string{"invalid"}}, {"defaults.backend", []string{""}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for _, populated := range []bool{false, true} {
				cfg := &native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Old"}, Volume: intPtr(19), Backend: "native", Shuffle: true}}
				if populated {
					cfg.Aliases = map[string]native.Alias{"a": {Playlist: "Focus", Volume: intPtr(25), Rooms: []string{"Study"}}}
				}
				before, err := json.Marshal(cfg)
				if err != nil {
					t.Fatal(err)
				}
				if err := setConfigPathValue(cfg, tc.key, tc.values); err == nil || classifyExitCode(err) != exitUsage {
					t.Fatalf("bad edit returned %v", err)
				}
				after, err := json.Marshal(cfg)
				if err != nil || string(before) != string(after) {
					t.Fatalf("rejected edit changed config: %s -> %s (%v)", before, after, err)
				}
			}
		})
	}
}

func TestConfigEditsPreserveSiblingMappings(t *testing.T) {
	cfg := &native.Config{}
	for _, group := range []string{"playlists", "volumeShortcuts"} {
		for _, key := range []string{"A.10", "B.10", "A.20"} {
			if err := setConfigPathValue(cfg, "native."+group+"."+key, []string{group + key}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, group := range []string{"playlists", "volumeShortcuts"} {
		for _, key := range []string{"A.10", "B.10", "A.20"} {
			if got, err := getConfigPathValue(cfg, "native."+group+"."+key); err != nil || got != group+key {
				t.Errorf("%s %s: %v, %v", group, key, got, err)
			}
		}
	}
}

func TestConfigAliasRoundTripAndRoomOwnership(t *testing.T) {
	cfg := &native.Config{}
	for _, tc := range []struct {
		key    string
		values []string
		want   any
	}{
		{"aliases.a.playlist", []string{" Focus "}, "Focus"},
		{"aliases.a.shortcut", []string{" My Shortcut "}, "My Shortcut"},
		{"aliases.a.shuffle", []string{"off"}, false},
		{"aliases.a.volume", []string{"0"}, 0},
		{"aliases.a.rooms", []string{" A ", "B"}, []string{"A", "B"}},
		{"defaults.rooms", []string{" X ", "Y"}, []string{"X", "Y"}},
	} {
		if err := setConfigPathValue(cfg, tc.key, tc.values); err != nil {
			t.Fatal(err)
		}
		got, err := getConfigPathValue(cfg, tc.key)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: %v %v", tc.key, got, err)
		}
		if rooms, ok := got.([]string); ok {
			rooms[0] = "changed"
			again, err := getConfigPathValue(cfg, tc.key)
			if err != nil || !reflect.DeepEqual(again, tc.want) {
				t.Fatalf("aliased %s: %v %v", tc.key, again, err)
			}
		}
	}
}

func TestConfigPathGetSet_RoundTrip(t *testing.T) {
	t.Parallel()

	cfg := &native.Config{
		Defaults: native.DefaultsConfig{
			Backend: "airplay",
			Rooms:   []string{"Bedroom"},
		},
		Aliases: map[string]native.Alias{},
		Native: native.NativeConfig{
			Playlists:       map[string]map[string]string{},
			VolumeShortcuts: map[string]map[string]string{},
		},
	}

	if err := setConfigPathValue(cfg, "aliases.work.backend", []string{"native"}); err != nil {
		t.Fatalf("set alias backend: %v", err)
	}
	if err := setConfigPathValue(cfg, "aliases.work.shuffle", []string{"true"}); err != nil {
		t.Fatalf("set alias shuffle: %v", err)
	}
	if err := setConfigPathValue(cfg, "native.playlists.Bedroom.Focus", []string{"BR Focus"}); err != nil {
		t.Fatalf("set native playlist mapping: %v", err)
	}
	if err := setConfigPathValue(cfg, "native.volumeShortcuts.Bedroom.30", []string{"BR Vol 30"}); err != nil {
		t.Fatalf("set native volume mapping: %v", err)
	}

	got, err := getConfigPathValue(cfg, "aliases.work.backend")
	if err != nil || got != "native" {
		t.Fatalf("get alias backend got=%v err=%v", got, err)
	}
	got, err = getConfigPathValue(cfg, "native.playlists.Bedroom.Focus")
	if err != nil || got != "BR Focus" {
		t.Fatalf("get native playlist got=%v err=%v", got, err)
	}
	got, err = getConfigPathValue(cfg, "native.volumeShortcuts.Bedroom.30")
	if err != nil || got != "BR Vol 30" {
		t.Fatalf("get native volume got=%v err=%v", got, err)
	}
}

func TestSetConfigPathValue_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	cfg := &native.Config{
		Aliases: map[string]native.Alias{},
	}
	if err := setConfigPathValue(cfg, "defaults.backend", []string{"bad"}); err == nil {
		t.Fatalf("expected invalid backend error")
	}
	if err := setConfigPathValue(cfg, "native.volumeShortcuts.Bedroom.xyz", []string{"x"}); err == nil {
		t.Fatalf("expected invalid volume key error")
	}
}

func TestSetConfigPathValue_Table(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		key     string
		values  []string
		wantErr bool
	}{
		{name: "defaults backend", key: "defaults.backend", values: []string{"native"}},
		{name: "defaults volume null", key: "defaults.volume", values: []string{"null"}},
		{name: "defaults rooms", key: "defaults.rooms", values: []string{"Bedroom", "Kitchen"}},
		{name: "alias playlist id", key: "aliases.evening.playlistId", values: []string{"ABC123"}},
		{name: "alias shuffle null", key: "aliases.evening.shuffle", values: []string{"null"}},
		{name: "native playlist mapping", key: "native.playlists.Bedroom.Focus", values: []string{"BR Focus"}},
		{name: "native volume mapping", key: "native.volumeShortcuts.Bedroom.25", values: []string{"BR Vol 25"}},
		{name: "bad alias path", key: "aliases..backend", values: []string{"airplay"}, wantErr: true},
		{name: "bad native volume key", key: "native.volumeShortcuts.Bedroom.xx", values: []string{"x"}, wantErr: true},
		{name: "unknown path", key: "defaults.nope", values: []string{"x"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &native.Config{
				Aliases: map[string]native.Alias{},
				Native: native.NativeConfig{
					Playlists:       map[string]map[string]string{},
					VolumeShortcuts: map[string]map[string]string{},
				},
			}
			err := setConfigPathValue(cfg, tc.key, tc.values)
			if (err != nil) != tc.wantErr {
				t.Fatalf("setConfigPathValue err=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGetConfigPathValue_Table(t *testing.T) {
	t.Parallel()

	v := 35
	b := true
	cfg := &native.Config{
		Defaults: native.DefaultsConfig{
			Backend: "airplay",
			Rooms:   []string{"Bedroom", "Kitchen"},
			Volume:  &v,
			Shuffle: true,
		},
		Aliases: map[string]native.Alias{
			"focus": {
				Backend:    "native",
				Rooms:      []string{"Bedroom"},
				Playlist:   "Deep Focus",
				PlaylistID: "P123",
				Shuffle:    &b,
				Volume:     &v,
				Shortcut:   "Focus Shortcut",
			},
		},
		Native: native.NativeConfig{
			Playlists: map[string]map[string]string{
				"Bedroom": {"Deep Focus": "BR Focus"},
			},
			VolumeShortcuts: map[string]map[string]string{
				"Bedroom": {"35": "BR Vol 35"},
			},
		},
	}

	tests := []struct {
		key     string
		want    any
		wantErr bool
	}{
		{key: "defaults.backend", want: "airplay"},
		{key: "defaults.rooms", want: []string{"Bedroom", "Kitchen"}},
		{key: "aliases.focus.playlistId", want: "P123"},
		{key: "native.playlists.Bedroom.Deep Focus", want: "BR Focus"},
		{key: "native.volumeShortcuts.Bedroom.35", want: "BR Vol 35"},
		{key: "aliases.missing.backend", wantErr: true},
		{key: "no.such.path", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			got, err := getConfigPathValue(cfg, tc.key)
			if (err != nil) != tc.wantErr {
				t.Fatalf("getConfigPathValue err=%v wantErr=%v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got=%#v want=%#v", got, tc.want)
			}
		})
	}
}

func TestGetConfigPathValue_NilOptionalsAndInvalidShapes(t *testing.T) {
	t.Parallel()

	cfg := &native.Config{
		Defaults: native.DefaultsConfig{
			Backend: "airplay",
		},
		Aliases: map[string]native.Alias{
			"focus": {
				Playlist: "Focus",
			},
		},
		Native: native.NativeConfig{
			Playlists:       map[string]map[string]string{},
			VolumeShortcuts: map[string]map[string]string{},
		},
	}

	got, err := getConfigPathValue(cfg, "defaults.volume")
	if err != nil || got != nil {
		t.Fatalf("defaults.volume got=%v err=%v, want nil,nil", got, err)
	}
	got, err = getConfigPathValue(cfg, "aliases.focus.shuffle")
	if err != nil || got != nil {
		t.Fatalf("aliases.focus.shuffle got=%v err=%v, want nil,nil", got, err)
	}
	got, err = getConfigPathValue(cfg, "aliases.focus.volume")
	if err != nil || got != nil {
		t.Fatalf("aliases.focus.volume got=%v err=%v, want nil,nil", got, err)
	}

	invalid := []string{
		"aliases.focus.backend.extra",
		"native.playlists.Bedroom",
		"native.playlists..Focus",
		"native.volumeShortcuts.Bedroom.",
		"native.volumeShortcuts.Bedroom.30.extra",
	}
	for _, key := range invalid {
		t.Run(key, func(t *testing.T) {
			if _, err := getConfigPathValue(cfg, key); err == nil {
				t.Fatalf("expected error for key=%q", key)
			}
		})
	}
}

func TestSetConfigPathValue_NullsAndInvalidShapes(t *testing.T) {
	t.Parallel()

	cfg := &native.Config{}

	if err := setConfigPathValue(cfg, "defaults.volume", []string{"null"}); err != nil {
		t.Fatalf("defaults.volume null: %v", err)
	}
	if cfg.Defaults.Volume != nil {
		t.Fatalf("defaults.volume expected nil, got %v", *cfg.Defaults.Volume)
	}

	if err := setConfigPathValue(cfg, "aliases.focus.shuffle", []string{"null"}); err != nil {
		t.Fatalf("aliases.focus.shuffle null: %v", err)
	}
	if got := cfg.Aliases["focus"].Shuffle; got != nil {
		t.Fatalf("aliases.focus.shuffle expected nil, got %v", *got)
	}

	if err := setConfigPathValue(cfg, "aliases.focus.volume", []string{"null"}); err != nil {
		t.Fatalf("aliases.focus.volume null: %v", err)
	}
	if got := cfg.Aliases["focus"].Volume; got != nil {
		t.Fatalf("aliases.focus.volume expected nil, got %v", *got)
	}

	bad := []struct {
		key    string
		values []string
	}{
		{key: "defaults.backend", values: []string{}},
		{key: "defaults.shuffle", values: []string{"true", "false"}},
		{key: "aliases.focus.backend.extra", values: []string{"airplay"}},
		{key: "native.playlists.Bedroom", values: []string{"Shortcut"}},
		{key: "native.playlists..Focus", values: []string{"Shortcut"}},
		{key: "native.volumeShortcuts.Bedroom.200", values: []string{"Shortcut"}},
		{key: "native.volumeShortcuts.Bedroom.10", values: []string{}},
	}
	for _, tc := range bad {
		t.Run(tc.key, func(t *testing.T) {
			if err := setConfigPathValue(cfg, tc.key, tc.values); err == nil {
				t.Fatalf("expected error for key=%q values=%v", tc.key, tc.values)
			}
		})
	}
}

func TestParseAutomationBytes_JSON(t *testing.T) {
	t.Parallel()

	doc, err := parseAutomationBytes([]byte(`{"version":"1","name":"json","steps":[{"type":"transport","action":"stop"}]}`))
	if err != nil {
		t.Fatalf("parse json automation: %v", err)
	}
	if doc.Name != "json" || len(doc.Steps) != 1 || doc.Steps[0].Type != "transport" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
}

func TestExecuteAutomationVolume_AirplayUsesGivenRooms(t *testing.T) {
	origSetDeviceVolume := playbackApp.setVolumeFn
	t.Cleanup(func() { playbackApp.setVolumeFn = origSetDeviceVolume })

	calls := 0
	playbackApp.setVolumeFn = func(_ context.Context, room string, value int) error {
		calls++
		if room != "Bedroom" || value != 35 {
			t.Fatalf("unexpected playbackApp.setVolumeFn args room=%q value=%d", room, value)
		}
		return nil
	}

	err := (automationVolumeSet{Backend: "airplay", Value: 35, Rooms: []string{"Bedroom"}}).execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("executeAutomationVolume: %v", err)
	}
	if calls != 1 {
		t.Fatalf("playbackApp.setVolumeFn calls=%d, want 1", calls)
	}
}

func TestExecuteAutomationWait_SuccessAndTimeout(t *testing.T) {
	origGetNowPlaying := playbackApp.nowPlayingFn
	t.Cleanup(func() {
		playbackApp.nowPlayingFn = origGetNowPlaying
	})

	playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) {
		return music.NowPlaying{PlayerState: "playing"}, nil
	}
	if err := (automationWait{State: "playing", timeout: 50 * time.Millisecond}).execute(context.Background(), nil); err != nil {
		t.Fatalf("executeAutomationWait success: %v", err)
	}

	playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) {
		return music.NowPlaying{PlayerState: "paused"}, nil
	}
	err := (automationWait{State: "playing", timeout: 20 * time.Millisecond}).execute(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "wait timeout") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}
