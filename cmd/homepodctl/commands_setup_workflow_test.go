package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func setupWorkflowEnvironment(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldLook, oldNow, oldDevices, oldPlaylists := lookPath, playbackApp.nowPlayingFn, listAirPlayDevices, listUserPlaylists
	oldTerminal, oldQuiet := setupInputIsTerminal, quiet
	t.Cleanup(func() {
		lookPath, playbackApp.nowPlayingFn, listAirPlayDevices, listUserPlaylists = oldLook, oldNow, oldDevices, oldPlaylists
		setupInputIsTerminal, quiet = oldTerminal, oldQuiet
	})
	quiet = false
	setupInputIsTerminal = func() bool { return true }
	lookPath = func(name string) (string, error) { return "/test/" + name, nil }
	playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) { return music.NowPlaying{}, nil }
	listAirPlayDevices = func(ctx context.Context) ([]music.AirPlayDevice, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("device discovery has no deadline")
		}
		return []music.AirPlayDevice{{Name: "Kitchen", Available: true, NetworkAddress: "private"}}, nil
	}
	listUserPlaylists = func(ctx context.Context, query string, limit int) ([]music.UserPlaylist, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("playlist discovery has no deadline")
		}
		if query != "" || limit != 0 {
			t.Errorf("setup enumeration query=%q limit=%d", query, limit)
		}
		return []music.UserPlaylist{{Name: "Zebra", PersistentID: "Z"}, {Name: "Focus", PersistentID: "F"}}, nil
	}
	path, err := native.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func setupWorkflowInput(t *testing.T, text string) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "input")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = f
	t.Cleanup(func() { os.Stdin = old; _ = f.Close() })
}

func TestSetupGuidedCancellationPreservesConfiguration(t *testing.T) {
	for _, existing := range []bool{false, true} {
		for _, input := range []string{"1\nq\n", "1\n"} {
			t.Run(strings.ReplaceAll(input, "\n", "/")+stringBool(existing), func(t *testing.T) {
				path := setupWorkflowEnvironment(t)
				var before []byte
				if existing {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					before = []byte(`{"defaults":{"backend":"airplay","rooms":["Offline"],"playlistId":"Z","volume":17},"aliases":{"night":{"rooms":["Offline"]}}}`)
					if err := os.WriteFile(path, before, 0o640); err != nil {
						t.Fatal(err)
					}
				}
				setupWorkflowInput(t, input)
				_, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--choose"}) })
				fatal, ok := recovered.(cliFatal)
				if !ok || !strings.Contains(fatal.err.Error(), "cancelled") {
					t.Fatalf("expected cancellation, got %v", recovered)
				}
				after, err := os.ReadFile(path)
				if existing {
					if err != nil || string(after) != string(before) {
						t.Fatalf("cancel changed saved config: %s, err=%v", after, err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("cancel created config: %s, err=%v", after, err)
				}
			})
		}
	}
}

func TestSetupGuidedCompletionSavesPlaybackDefaults(t *testing.T) {
	setupWorkflowEnvironment(t)
	setupWorkflowInput(t, "1\nfocus\n1\n")
	out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--choose"}) })
	if recovered != nil {
		t.Fatal(recovered)
	}
	cfg, err := native.LoadConfigOptional()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Defaults.Rooms, []string{"Kitchen"}) || cfg.Defaults.PlaylistID != "F" || cfg.Defaults.Volume != nil || len(cfg.Aliases) != 0 || len(cfg.Native.Playlists) != 0 {
		t.Fatalf("unexpected saved preferences: %+v", cfg)
	}
	requireSetupSummary(t, out, `Saved "Focus" for "Kitchen".`, "Playback is unchanged.", "homepodctl play --dry-run")
	if !strings.Contains(out, "- homepodctl play\n") || !strings.Contains(out, "- homepodctl status\n") {
		t.Fatalf("saved playback defaults have no simple next step: %s", out)
	}
}

func TestSetupDisplaysRoomListLikePlaybackPreview(t *testing.T) {
	setupWorkflowEnvironment(t)
	listAirPlayDevices = func(context.Context) ([]music.AirPlayDevice, error) {
		return []music.AirPlayDevice{{Name: "Kitchen", Available: true}, {Name: "Den, West", Available: true}}, nil
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--strict", "--room", "Kitchen", "--room", "Den, West", "--playlist-id", "F"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	requireSetupSummary(t, out, `Saved "Focus" for "Kitchen" and "Den, West".`)
	if !strings.Contains(out, `defaults backend=airplay rooms=["Kitchen", "Den, West"] playlist_id="F"`) {
		t.Fatalf("unexpected defaults line: %s", out)
	}
}

func TestSetupExplicitPlaylistSavesDefaultsWithoutSelection(t *testing.T) {
	for _, choose := range []bool{false, true} {
		t.Run(stringBool(choose), func(t *testing.T) {
			setupWorkflowEnvironment(t)
			setupWorkflowInput(t, "")
			args := []string{"--room", "Kitchen", "--playlist-id", "F"}
			if choose {
				args = append(args, "--choose")
			} else {
				args = append(args, "--no-input", "--json")
			}
			out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), args) })
			if recovered != nil {
				t.Fatal(recovered)
			}
			cfg, err := native.LoadConfigOptional()
			if err != nil || cfg.Defaults.PlaylistID != "F" || !reflect.DeepEqual(cfg.Defaults.Rooms, []string{"Kitchen"}) {
				t.Fatalf("explicit defaults not saved: %+v %v", cfg, err)
			}
			if !choose {
				var report setupResult
				if err := json.Unmarshal([]byte(out), &report); err != nil {
					t.Fatal(err)
				}
				if report.Defaults.PlaylistID != "F" || !report.ConfigUpdated || len(report.Next) < 2 || report.Next[0] != "homepodctl play" || report.Next[1] != "homepodctl status" {
					t.Fatalf("unexpected next step: %+v", report)
				}
			}
		})
	}
}

func TestSetupSkippingPlaylistPreservesSavedDefault(t *testing.T) {
	path := setupWorkflowEnvironment(t)
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Backend: "airplay", Rooms: []string{"Kitchen"}, PlaylistID: "Z"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	setupWorkflowInput(t, "\n\n")
	out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--choose"}) })
	if recovered != nil {
		t.Fatal(recovered)
	}
	requireSetupSummary(t, out, `Kept "Zebra" for "Kitchen".`, "homepodctl play --dry-run")
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("skipping preferences changed saved default playlist")
	}
}

func TestSetupGuidedSkippingReportsSavedDefaults(t *testing.T) {
	setupWorkflowEnvironment(t)
	setupWorkflowInput(t, "\n\n")
	out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--choose"}) })
	if recovered != nil {
		t.Fatal(recovered)
	}
	cfg, err := native.LoadConfigOptional()
	if err != nil || cfg.Defaults.Rooms == nil || len(cfg.Defaults.Rooms) != 0 {
		t.Fatalf("unexpected fresh defaults: %+v %v", cfg, err)
	}
	if !strings.Contains(out, "updated=false") || !strings.Contains(out, "--room='Kitchen'") {
		t.Fatalf("unexpected skipped setup report: %s", out)
	}
}

func TestSetupPlaylistFailureIsNonfatalAndPreservesExplicitRooms(t *testing.T) {
	setupWorkflowEnvironment(t)
	listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
		return nil, errors.New("library denied")
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--room", "Offline", "--no-input", "--json"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	var report setupResult
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if !report.OK || report.PlaylistError != "library denied" || len(report.Warnings) < 2 || len(report.Playlists) != 0 || len(report.Devices) != 1 || report.Devices[0].NetworkAddress != "" {
		t.Fatalf("unexpected report: %+v", report)
	}
	for _, command := range report.Next {
		if strings.Contains(command, "homepodctl play ") {
			t.Fatalf("suggested playback despite missing room and playlists: %s", command)
		}
	}
	cfg, err := native.LoadConfigOptional()
	if err != nil || !reflect.DeepEqual(cfg.Defaults.Rooms, []string{"Offline"}) {
		t.Fatalf("requested default not saved: %+v %v", cfg, err)
	}
}

func TestSetupMinimalConfigurationNeedsNoAliasRecovery(t *testing.T) {
	setupWorkflowEnvironment(t)
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--no-input", "--json"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	var report setupResult
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	for _, check := range report.Doctor.Checks {
		if check.Name == "config" {
			if check.Status != "pass" || check.Tip != "" {
				t.Fatalf("minimal config suggests unnecessary recovery: %+v", check)
			}
			return
		}
	}
	t.Fatal("missing config diagnostic")
}

func TestSetupRejectsChooseForSavedNativeBackend(t *testing.T) {
	path := setupWorkflowEnvironment(t)
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Backend: "native"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	_, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--choose"}) })
	fatal, ok := recovered.(cliFatal)
	if !ok || classifyExitCode(fatal.err) != exitUsage {
		t.Fatalf("expected usage error, got %v", recovered)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("native chooser rejection modified config")
	}
}

func stringBool(value bool) string {
	if value {
		return "existing"
	}
	return "new"
}

func TestSetupReportsRoomDiscoveryAndOriginalMembership(t *testing.T) {
	setupWorkflowEnvironment(t)
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{
		Backend: "airplay", Rooms: []string{"Kitchen", "Living Room"},
	}}); err != nil {
		t.Fatal(err)
	}
	listAirPlayDevices = func(context.Context) ([]music.AirPlayDevice, error) {
		return []music.AirPlayDevice{
			{Name: "Kitchen"}, {Name: "Studio", Available: true}, {Name: "Studio"},
			{Name: "Desk", Available: true},
		}, nil
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--json", "--no-input", "--room", "Living Rom", "--room", "Kitchen", "--room", "Studio", "--room", "Desk"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	var report struct {
		Warnings  []string
		OK        bool `json:"ok"`
		Discovery struct {
			Rooms any `json:"rooms"`
		} `json:"discovery"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	want := []any{
		map[string]any{"name": "Living Rom", "state": "missing", "previouslySaved": false},
		map[string]any{"name": "Kitchen", "state": "unavailable", "previouslySaved": true},
		map[string]any{"name": "Studio", "state": "ambiguous", "previouslySaved": false},
		map[string]any{"name": "Desk", "state": "available", "previouslySaved": false},
	}
	if !report.OK || !reflect.DeepEqual(report.Discovery.Rooms, want) {
		t.Fatalf("want warning-only success and room checks in saved order, got %s", out)
	}
	warnings := strings.Join(report.Warnings, "\n")
	for _, message := range []string{`Saved room "Living Rom"`, `Default room "Kitchen" is unavailable`, "repeat --room", "homepodctl devices", "setup --no-input --strict --room"} {
		if !strings.Contains(warnings, message) {
			t.Errorf("missing %q in %s", message, warnings)
		}
	}
}

func TestSetupDiscoversTrimmedPlaylistIDWithoutRewriting(t *testing.T) {
	path := setupWorkflowEnvironment(t)
	const saved = " F "
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Kitchen"}, PlaylistID: saved}}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), []string{"--json"}) })
	var report setupResult
	if recovered != nil || json.Unmarshal([]byte(out), &report) != nil || report.Discovery == nil ||
		report.Discovery.Playlist != (setupPlaylist{State: "found", Name: "Focus"}) || report.Defaults.PlaylistID != saved {
		t.Fatalf("unexpected discovery: %s %v", out, recovered)
	}
	if after, err := os.ReadFile(path); err != nil || string(before) != string(after) {
		t.Fatalf("discovery changed saved config: %s %v", after, err)
	}
}

func TestSetupReportsSavedAndKeptIDsWhenLibraryFails(t *testing.T) {
	setupWorkflowEnvironment(t)
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Kitchen"}, PlaylistID: "OLD"}}); err != nil {
		t.Fatal(err)
	}
	listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
		return nil, errors.New("access denied")
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--playlist-id", "NEW", "--no-input"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	requireSetupSummary(t, out, `Saved playlist ID "NEW"`, "Could not verify")

	out, recovered = captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--json"})
	})
	var report setupResult
	if recovered != nil || json.Unmarshal([]byte(out), &report) != nil || report.Defaults.PlaylistID != "NEW" ||
		report.ConfigUpdated || !strings.Contains(strings.Join(report.Warnings, " "), `Kept playlist ID "NEW"`) {
		t.Fatalf("unexpected result on retry: %s %v", out, recovered)
	}
}

func TestSetupPlaylistDiscovery(t *testing.T) {
	for _, tc := range []struct {
		name, id, state, title string
		failed                 bool
	}{
		{name: "unset", state: "unset"},
		{name: "found", id: "F", state: "found", title: "Focus"},
		{name: "missing", id: "OLD", state: "missing"},
		{name: "blank name", id: "B", state: "unnamed"},
		{name: "failed read", id: "F", state: "unchecked", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupWorkflowEnvironment(t)
			if tc.state == "unnamed" {
				listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
					return []music.UserPlaylist{{Name: "  ", PersistentID: "B"}, {Name: "Focus", PersistentID: "F"}}, nil
				}
			}
			if tc.failed {
				listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
					return []music.UserPlaylist{{Name: "Partial", PersistentID: "F"}}, errors.New("access denied")
				}
			}
			args := []string{"--json"}
			if tc.id != "" {
				args = append(args, "--playlist-id", tc.id)
			}
			out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), args) })
			if recovered != nil {
				t.Fatal(recovered)
			}
			var report struct {
				Discovery struct {
					Rooms    []any
					Playlist struct{ State, Name string }
				}
				Playlists []music.UserPlaylist
				Warnings  []string
				Next      []string
			}
			if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatal(err)
			}
			got := report.Discovery
			if tc.state == "unnamed" {
				warning := strings.Join(report.Warnings, " ")
				if !strings.Contains(warning, "blank name") || !strings.Contains(warning, "Rename") || strings.Contains(warning, "not found") {
					t.Errorf("unexpected warning for unnamed playlist: %s", warning)
				}
				for _, step := range report.Next {
					if step == "homepodctl play" || strings.HasPrefix(step, "homepodctl play ") {
						t.Errorf("suggested playback for an unnamed playlist: %s", step)
					}
				}
			}
			if tc.state == "missing" && !strings.Contains(strings.Join(report.Warnings, " "), "setup --no-input --strict --playlist-id") {
				t.Errorf("missing strict recovery for an unknown playlist: %v", report.Warnings)
			}
			if got.Rooms == nil || len(got.Rooms) != 0 || got.Playlist.State != tc.state || got.Playlist.Name != tc.title || (tc.failed && len(report.Playlists) > 0) {
				t.Fatalf("unexpected discovery or partial suggestions: %+v", report)
			}
		})
	}
}

func requireSetupSummary(t *testing.T, out string, want ...string) {
	t.Helper()
	summary, _, ok := strings.Cut(out, "setup ok=")
	if !ok {
		t.Fatalf("missing diagnostics: %s", out)
	}
	for _, text := range want {
		if !strings.Contains(summary, text) {
			t.Errorf("missing %q before diagnostics in %q", text, summary)
		}
	}
}

func TestSetupSummarizesIncompleteDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"plain", "", []string{"No default rooms or playlist", "homepodctl setup --choose"}},
		{"skip playlist", "1\n\n", []string{`Saved "Kitchen" as the default room.`, "No default playlist", "homepodctl play on its own", "homepodctl setup --choose"}},
		{"skip rooms", "\nfocus\n1\n", []string{"Saved \"Focus\"", "No default rooms", "Music's current outputs", "homepodctl setup --choose"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupWorkflowEnvironment(t)
			var args []string
			if tc.input != "" {
				args = []string{"--choose"}
				setupWorkflowInput(t, tc.input)
			}
			out, recovered := captureStdoutAndRecover(t, func() { cmdSetup(context.Background(), args) })
			if recovered != nil {
				t.Fatal(recovered)
			}
			requireSetupSummary(t, out, tc.want...)
			if strings.Contains(out, "homepodctl play --dry-run") {
				t.Errorf("incomplete setup suggested the saved pair: %s", out)
			}
			hasSuggestions := strings.Contains(out, "2 playlist suggestions") && strings.Contains(out, "homepodctl playlists --query")
			if hasSuggestions != (tc.name != "skip rooms") {
				t.Errorf("unexpected suggestion label: %s", out)
			}
		})
	}
}

func TestSetupDoesNotOfferRoomChooserWhenNothingIsSelectable(t *testing.T) {
	setupWorkflowEnvironment(t)
	listAirPlayDevices = func(context.Context) ([]music.AirPlayDevice, error) {
		return []music.AirPlayDevice{{Name: "Kitchen"}, {Name: "Studio", Available: true}, {Name: "Studio"}}, nil
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--playlist-id", "F"})
	})
	if recovered != nil {
		t.Fatal(recovered)
	}
	requireSetupSummary(t, out, "No available destination")
	if strings.Contains(out, "To save rooms") || strings.Contains(out, "play --dry-run") {
		t.Fatalf("no room can be selected: %s", out)
	}
}
