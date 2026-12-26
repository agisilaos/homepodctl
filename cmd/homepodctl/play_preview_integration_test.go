package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCLITextPreviewTargets(t *testing.T) {
	cli := newCLIHarness(t)
	for _, setting := range [][]string{
		{"defaults.rooms", "Living Room"},
		{"defaults.playlistId", "SAVED"},
		{"aliases.evening.shortcut", "Evening Mix"},
	} {
		if result := cli.run(t, "config", "set", setting[0], setting[1]); result.ExitCode != 0 {
			t.Fatalf("configure: %+v", result)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"play", "--dry-run"}, `dry-run action=play backend=airplay rooms=["Living Room"] playlist_id="SAVED" shuffle=false`},
		{[]string{"plan", "play"}, `plan command=play action=play backend=airplay dry_run=true rooms=["Living Room"] playlist_id="SAVED" shuffle=false`},
		{[]string{"play", "--dry-run", "--plain", "--playlist", `Mix "B"`, "--volume", "0"}, `dry-run action=play backend=airplay rooms=["Living Room"] playlist="Mix \"B\"" volume=0 shuffle=false`},
		{[]string{"plan", "play", "--backend", "native", "Focus"}, `plan command=play action=play backend=native dry_run=true rooms=["Living Room"] playlist="Focus"`},
		{[]string{"run", "evening", "--dry-run"}, `dry-run action=run backend=airplay rooms=["Living Room"] shortcut="Evening Mix"`},
		{[]string{"plan", "volume", "0"}, `plan command=volume action=volume backend=airplay dry_run=true rooms=["Living Room"] volume=0`},
	} {
		result := cli.run(t, tc.args...)
		if result.ExitCode != 0 || result.Stderr != "" || result.Stdout != tc.want+"\n" {
			t.Errorf("%v: got %+v, want %q", tc.args, result, tc.want)
		}
	}
}

func TestCLIPreviewRoomBoundaries(t *testing.T) {
	cli := newCLIHarness(t)
	for _, args := range [][]string{
		{"play", "--dry-run"},
		{"play", "--dry-run", "--plain"},
		{"plan", "play"},
	} {
		args = append(args, "--room", "Kitchen", "--room", "Living Room", "--room", `Den, "West"`, "--room", "Line\nBreak", "--room", "", "--room", " ", "--playlist-id", "ID")
		result := cli.run(t, args...)
		const want = `rooms=["Kitchen", "Living Room", "Den, \"West\"", "Line\nBreak", "", " "] playlist_id="ID"`
		if result.ExitCode != 0 || result.Stderr != "" || !strings.Contains(result.Stdout, want) || strings.Count(result.Stdout, "\n") != 1 {
			t.Errorf("%v: got %+v, want one line containing %s", args, result, want)
		}
	}
}

func TestCLIPlayPreviewSettings(t *testing.T) {
	cli := newCLIHarness(t)
	for _, args := range [][]string{
		{"config", "set", "defaults.rooms", "Bedroom"},
		{"config", "set", "defaults.shuffle", "true"},
	} {
		if result := cli.run(t, args...); result.ExitCode != 0 {
			t.Fatalf("configure defaults: %+v", result)
		}
	}
	for _, tc := range []struct {
		name          string
		defaultVolume string
		args          []string
		volume        *int
		shuffle       *bool
	}{
		{"defaults", "25", nil, intPtr(25), boolPtr(true)},
		{"overrides", "25", []string{"--volume", "90", "--shuffle", "false"}, intPtr(90), boolPtr(false)},
		{"zero and false", "25", []string{"--volume", "0", "--shuffle", "false"}, intPtr(0), boolPtr(false)},
		{"unchanged volume", "null", nil, nil, boolPtr(true)},
		{"native ignores settings", "25", []string{"--backend", "native", "--volume", "90", "--shuffle", "false"}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if result := cli.run(t, "config", "set", "defaults.volume", tc.defaultVolume); result.ExitCode != 0 {
				t.Fatalf("configure volume: %+v", result)
			}
			for _, plan := range []bool{false, true} {
				for _, format := range []string{"text", "plain", "json"} {
					if plan && format == "plain" {
						continue // plan has no --plain flag.
					}
					args := []string{"play", "chill", "--dry-run", "--no-input"}
					if plan {
						args = []string{"plan", "play", "chill", "--no-input"}
					}
					args = append(args, tc.args...)
					if format != "text" {
						args = append(args, "--"+format)
					}
					result := cli.run(t, args...)
					if result.ExitCode != 0 || result.Stderr != "" {
						t.Fatalf("preview failed: %+v", result)
					}
					if format == "json" {
						var payload map[string]any
						if err := json.Unmarshal([]byte(result.Stdout), &payload); err != nil {
							t.Fatal(err)
						}
						if plan {
							var ok bool
							payload, ok = payload["plan"].(map[string]any)
							if !ok {
								t.Fatal("missing plan object")
							}
						}
						volume, hasVolume := payload["volume"]
						shuffle, hasShuffle := payload["shuffle"]
						if hasVolume != (tc.volume != nil) || (tc.volume != nil && volume != float64(*tc.volume)) {
							t.Fatalf("unexpected volume: %s", result.Stdout)
						}
						if hasShuffle != (tc.shuffle != nil) || (tc.shuffle != nil && shuffle != *tc.shuffle) {
							t.Fatalf("unexpected shuffle: %s", result.Stdout)
						}
						continue
					}
					if tc.volume == nil {
						if strings.Contains(result.Stdout, " volume=") {
							t.Fatalf("unexpected volume: %s", result.Stdout)
						}
					} else if !strings.Contains(result.Stdout, fmt.Sprintf(" volume=%d", *tc.volume)) {
						t.Fatalf("missing effective volume: %s", result.Stdout)
					}
					if tc.shuffle == nil {
						if strings.Contains(result.Stdout, " shuffle=") {
							t.Fatalf("unexpected shuffle: %s", result.Stdout)
						}
					} else if !strings.Contains(result.Stdout, fmt.Sprintf(" shuffle=%t", *tc.shuffle)) {
						t.Fatalf("missing effective shuffle: %s", result.Stdout)
					}
				}
			}
		})
	}
}
