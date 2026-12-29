package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestAliasReceiptsReportResolvedTargets(t *testing.T) {
	for _, tc := range []struct {
		name         string
		alias        native.Alias
		dry          bool
		playlist, id string
		calls        []string
	}{
		{"query", native.Alias{Playlist: "Focus"}, false, "Focus", "A", []string{"search:Focus", "outputs:Office", "play:A", "now"}},
		{"padded preview", native.Alias{PlaylistID: " A "}, true, "", "A", nil},
		{"pinned", native.Alias{Playlist: "Stale", PlaylistID: " A "}, false, "", "A", []string{"lookup:A", "outputs:Office", "play:A", "now"}},
		{"native preview", native.Alias{Backend: "native", PlaylistID: "A"}, true, "A", "A", nil},
		{"native lookup", native.Alias{Backend: "native", PlaylistID: "A"}, false, "Focus Mix", "A", []string{"lookup:A", "shortcut:Start"}},
		{"native name", native.Alias{Backend: "native", Playlist: "Focus Mix", PlaylistID: "B"}, false, "Focus Mix", "", []string{"shortcut:Start"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recordPlayBackend(t)
			r.nowErr = errors.New("observation unavailable")
			cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: "airplay", Rooms: []string{"Office"}}, Aliases: map[string]native.Alias{"mix": tc.alias}, Native: native.NativeConfig{Playlists: map[string]map[string]string{"Office": {"Focus Mix": "Start"}}}}
			out := captureStdout(t, func() { cmdRun(t.Context(), cfg, []string{"mix", "--json", fmt.Sprintf("--dry-run=%t", tc.dry)}) })
			var got actionResult
			if err := json.Unmarshal([]byte(out), &got); err != nil || !got.OK || got.Playlist != tc.playlist || got.PlaylistID != tc.id || got.NowPlaying != nil || got.Confirmation != "" || !slices.Equal(r.calls, tc.calls) {
				t.Fatalf("calls=%v result=%s err=%v", r.calls, out, err)
			}
		})
	}
}

func TestBlankPinnedIDCannotFallThroughToPlayback(t *testing.T) {
	r := recordPlayBackend(t)
	cfg := &native.Config{
		Defaults: native.DefaultsConfig{Backend: "airplay", Rooms: []string{"Office"}},
		Aliases:  map[string]native.Alias{"mix": {Playlist: "Focus", PlaylistID: "   "}},
	}
	data := captureStdout(t, func() { cmdAliases(cfg, []string{"--json"}) })
	var rows []struct {
		InvalidPlaylistID bool `json:"invalidPlaylistId"`
		Target            string
	}
	if err := json.Unmarshal([]byte(data), &rows); err != nil || len(rows) != 1 || !rows[0].InvalidPlaylistID || rows[0].Target != "Focus" {
		t.Errorf("missing invalid pin marker: %s (%v)", data, err)
	}
	if table := captureStdout(t, func() { cmdAliases(cfg, nil) }); !strings.Contains(table, "invalid playlistId") {
		t.Errorf("table = %q", table)
	}
	for _, args := range [][]string{{"mix"}, {"mix", "--dry-run"}} {
		out, recovered := captureStdoutAndRecover(t, func() { cmdRun(t.Context(), cfg, args) })
		fatal, ok := recovered.(cliFatal)
		if !ok || !strings.Contains(fatal.err.Error(), "playlist persistent ID is required") || out != "" || len(r.calls) > 0 {
			t.Fatalf("args=%v panic=%v out=%q calls=%v", args, recovered, out, r.calls)
		}
	}
}

func TestAliasListPreservesLabelAndShowsEffectiveTarget(t *testing.T) {
	for _, tc := range []struct{ backend, shortcut, target, id, shown string }{
		{"airplay", "", "Label", "PIN", "PIN"},
		{"native", "", "Label", "", "Label"},
		{"airplay", "Wake", "shortcut:Wake", "", "shortcut:Wake"},
	} {
		cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: tc.backend}, Aliases: map[string]native.Alias{"mix": {Playlist: "Label", PlaylistID: " PIN ", Shortcut: tc.shortcut}}}
		data := captureStdout(t, func() { cmdAliases(cfg, []string{"--json"}) })
		if strings.Contains(data, "invalidPlaylistId") {
			t.Errorf("unexpected invalid pin marker: %s", data)
		}
		var rows []struct{ Target, PlaylistID string }
		if err := json.Unmarshal([]byte(data), &rows); err != nil || len(rows) != 1 || rows[0].Target != tc.target || rows[0].PlaylistID != tc.id {
			t.Errorf("%s: %s (%v)", tc.backend, data, err)
		}
		table := captureStdout(t, func() { cmdAliases(cfg, nil) })
		if !strings.HasSuffix(strings.TrimSpace(table), tc.shown) {
			t.Errorf("want %q in table %q", tc.shown, table)
		}
	}
}

func TestShortcutAliasDoesNotFallThrough(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cfg := &native.Config{Aliases: map[string]native.Alias{"mix": {Shortcut: "Wake", Backend: "airplay", Playlist: "Focus", Rooms: []string{"Office"}}}}
	for _, fail := range []bool{false, true} {
		r := recordPlayBackend(t)
		failure := errors.New("shortcut failed")
		runNativeShortcut = func(_ context.Context, name string) error {
			r.calls = append(r.calls, "shortcut:"+name)
			if fail {
				return failure
			}
			return nil
		}
		out, recovered := captureStdoutAndRecover(t, func() { cmdRun(t.Context(), cfg, []string{"mix", "--json"}) })
		if !slices.Equal(r.calls, []string{"shortcut:Wake"}) {
			t.Fatalf("calls=%v", r.calls)
		}
		if fail {
			fatal, ok := recovered.(cliFatal)
			if !ok || !errors.Is(fatal.err, failure) || out != "" {
				t.Fatalf("panic=%v out=%q", recovered, out)
			}
		} else if recovered != nil || !strings.Contains(out, `"shortcut": "Wake"`) {
			t.Fatalf("panic=%v out=%q", recovered, out)
		}
	}
}

func TestPlaylistListForwardsOptionsAndErrors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	old := listUserPlaylists
	t.Cleanup(func() { listUserPlaylists = old })
	failure := errors.New("playlist discovery failed")
	listUserPlaylists = func(_ context.Context, q string, n int) ([]music.UserPlaylist, error) {
		if q == "missing" {
			return nil, failure
		}
		if q != "Νύχτα" || n != 16 {
			t.Fatalf("query=%q limit=%d", q, n)
		}
		return []music.UserPlaylist{{PersistentID: "A", Name: "Νύχτα"}}, nil
	}
	out := captureStdout(t, func() { cmdPlaylists(t.Context(), []string{"--plain", "--query", "Νύχτα", "--limit", "0x10"}) })
	if out != "A\tΝύχτα\n" {
		t.Fatalf("out=%q", out)
	}
	out, recovered := captureStdoutAndRecover(t, func() { cmdPlaylists(t.Context(), []string{"--query", "missing", "--json"}) })
	if fatal, ok := recovered.(cliFatal); !ok || !errors.Is(fatal.err, failure) || out != "" {
		t.Fatalf("failure=%v out=%q", recovered, out)
	}
}

func TestBackendOverridesForPlayAndVolume(t *testing.T) {
	r := recordPlayBackend(t)
	for _, tc := range []struct{ saved, override, want string }{
		{"native", "", "native"}, {"airplay", "native", "native"}, {"native", "airplay", "airplay"},
	} {
		cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: tc.saved, Rooms: []string{"Office"}}}
		var args []string
		if tc.override != "" {
			args = []string{"--backend", tc.override}
		}
		play, err := runPlayJSON(t, cfg, append(args, "Focus"), true)
		out := captureStdout(t, func() { cmdVolume(t.Context(), cfg, "volume", append(args, "0", "--dry-run", "--json")) })
		var volume actionResult
		if err != nil || json.Unmarshal([]byte(out), &volume) != nil || play.Backend != tc.want || volume.Backend != tc.want || len(r.calls) != 0 {
			t.Errorf("%+v play=%+v volume=%s calls=%v err=%v", tc, play, out, r.calls, err)
		}
	}
}
