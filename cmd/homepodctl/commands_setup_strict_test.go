package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestSetupStrictRejectsWholeChange(t *testing.T) {
	for _, tc := range []struct {
		name, room, playlist, want string
	}{
		{"missing room", "Kitchn", "F", `"Kitchn"`},
		{"offline", "Patio", "F", "unavailable"},
		{"duplicate name", "Studio", "F", "ambiguous"},
		{"missing playlist", "Kitchen", "bad", `"bad"`},
		{"empty playlist name", "Kitchen", "empty", `playlist ID "empty" has a blank name`},
		{"blank playlist name", "Kitchen", "blank", `playlist ID "blank" has a blank name`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := setupWorkflowEnvironment(t)
			listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
				return []music.UserPlaylist{
					{Name: "Focus", PersistentID: "F"}, {Name: "Zebra", PersistentID: "Z"},
					{PersistentID: "empty"}, {Name: " \t ", PersistentID: "blank"},
				}, nil
			}
			listAirPlayDevices = func(context.Context) ([]music.AirPlayDevice, error) {
				return []music.AirPlayDevice{
					{Name: "Kitchen", Available: true}, {Name: "Patio"},
					{Name: "Studio", Available: true}, {Name: "Studio"},
				}, nil
			}
			if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Kitchen"}, PlaylistID: "Z"}}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			out, recovered := captureStdoutAndRecover(t, func() {
				cmdSetup(context.Background(), []string{"--strict", "--no-input", "--json", "--room", "Kitchen", "--room", tc.room, "--playlist-id", tc.playlist})
			})
			fatal, ok := recovered.(cliFatal)
			if !ok || classifyExitCode(fatal.err) != exitConfig || !strings.Contains(fatal.err.Error(), tc.want) || out != "" {
				t.Fatalf("expected strict config error with %q, got %v, stdout=%q", tc.want, recovered, out)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != string(before) {
				t.Fatalf("rejected update changed file: %s, err=%v", after, err)
			}
		})
	}
}

func TestCLISetupStrictConfigPathFailure(t *testing.T) {
	cli := setupCLIHarness(t, false)
	cli.env = append(cli.env, "HOME=", "XDG_CONFIG_HOME=")
	result := cli.run(t, "setup", "--strict", "--room", "Kitchen", "--json")
	var response jsonErrorResponse
	if err := json.Unmarshal([]byte(result.Stderr), &response); err != nil || result.Stdout != "" ||
		result.ExitCode != exitConfig || response.Error.Code != "CONFIG_ERROR" || !strings.Contains(response.Error.Message, "resolve config") {
		t.Fatalf("unexpected config resolution failure: %+v", result)
	}
}

func TestCLISetupStrictNoFileOnRejection(t *testing.T) {
	for _, fail := range []bool{false, true} {
		cli := setupCLIHarness(t, fail)
		result := cli.run(t, "setup", "--strict", "--room", "Kitchen", "--json")
		wantExit, wantCode := exitConfig, "CONFIG_ERROR"
		if fail {
			wantExit, wantCode = exitGeneric, "GENERIC_ERROR"
		}
		var response jsonErrorResponse
		if err := json.Unmarshal([]byte(result.Stderr), &response); err != nil || response.OK ||
			response.Error.Code != wantCode || response.Error.ExitCode != wantExit || result.ExitCode != wantExit ||
			result.Stdout != "" || !strings.Contains(response.Error.Message, "No changes saved") {
			t.Fatalf("unexpected strict CLI result: %+v", result)
		}
		t.Setenv("HOME", cli.home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(cli.home, "config"))
		path, err := native.ConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("strict rejection initialized config: %v", err)
		}
	}
}

func TestSetupStrictSavesFromOneDiscovery(t *testing.T) {
	setupWorkflowEnvironment(t)
	var devices, playlists int
	listAirPlayDevices = func(context.Context) ([]music.AirPlayDevice, error) {
		devices++
		return []music.AirPlayDevice{{Name: "Kitchen", Available: true}, {Name: "Living Room", Available: true}}, nil
	}
	listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
		playlists++
		return []music.UserPlaylist{
			{Name: "A", PersistentID: "1"}, {Name: "B", PersistentID: "2"},
			{Name: "C", PersistentID: "3"}, {Name: "Focus", PersistentID: "4"},
		}, nil
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--no-input", "--strict", "--room", "Kitchen", "--room", "Living Room", "--playlist-id", "4", "--json"})
	})
	if recovered != nil || devices != 1 || playlists != 1 {
		t.Fatalf("exit=%v devices=%d playlists=%d", recovered, devices, playlists)
	}
	var result setupResult
	if err := json.Unmarshal([]byte(out), &result); err != nil || !result.OK || !result.ConfigUpdated || result.Discovery == nil || result.Discovery.Playlist.Name != "Focus" {
		t.Fatalf("unexpected report: %s", out)
	}
	cfg, err := native.LoadConfigOptional()
	if err != nil || !slices.Equal(cfg.Defaults.Rooms, []string{"Kitchen", "Living Room"}) || cfg.Defaults.PlaylistID != "4" {
		t.Fatalf("unexpected defaults: %+v, %v", cfg, err)
	}
}

func TestSetupStrictChecksOnlySuppliedPreferences(t *testing.T) {
	setupWorkflowEnvironment(t)
	if err := native.SaveConfig(&native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Offline"}}}); err != nil {
		t.Fatal(err)
	}
	out, recovered := captureStdoutAndRecover(t, func() {
		cmdSetup(context.Background(), []string{"--strict", "--playlist-id", "F"})
	})
	if recovered != nil || !strings.Contains(out, "Kept the saved preference") {
		t.Fatalf("saved room blocked playlist change: %s %v", out, recovered)
	}
	cfg, err := native.LoadConfigOptional()
	if err != nil || !slices.Equal(cfg.Defaults.Rooms, []string{"Offline"}) || cfg.Defaults.PlaylistID != "F" {
		t.Fatalf("unexpected defaults: %+v, %v", cfg, err)
	}
}

func TestSetupStrictFailsClosed(t *testing.T) {
	for _, cause := range []string{"library", "doctor"} {
		t.Run(cause, func(t *testing.T) {
			path := setupWorkflowEnvironment(t)
			if cause == "library" {
				listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) {
					return []music.UserPlaylist{{Name: "Focus", PersistentID: "F"}}, errors.New("access denied")
				}
			} else {
				lookPath = func(string) (string, error) { return "", errors.New("not found") }
			}
			quiet = true
			out, recovered := captureStdoutAndRecover(t, func() {
				cmdSetup(context.Background(), []string{"--strict", "--room", "Kitchen", "--playlist-id", "F"})
			})
			if fatal, ok := recovered.(cliFatal); !ok || classifyExitCode(fatal.err) != exitGeneric || out != "" {
				t.Fatalf("unexpected failure: %v, stdout=%q", recovered, out)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("failed check created config: %v", err)
			}
		})
	}
}
