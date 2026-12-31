package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func (cli *cliHarness) saveSetting(t *testing.T, key string, values ...string) {
	t.Helper()
	got := cli.run(t, append([]string{"config", "set", key}, values...)...)
	if got.ExitCode != 0 || got.Stderr != "" {
		t.Fatalf("set %s: %+v", key, got)
	}
}

func TestSavedAliasPlan(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	if got := cli.run(t, "config-init"); got.ExitCode != 0 {
		t.Fatal(got)
	}
	cli.saveSetting(t, "defaults.rooms", "Den", "Office")
	cli.saveSetting(t, "defaults.volume", "32")
	cli.saveSetting(t, "defaults.shuffle", "true")
	cli.saveSetting(t, "aliases.mix.playlist", "--live")
	check := func(rooms []string, volume int, shuffle *bool) {
		t.Helper()
		got := cli.run(t, "plan", "run", "mix", "--json")
		var wrapper struct {
			OK   bool
			Plan actionResult
		}
		want := actionResult{OK: true, Action: "run", DryRun: true, Backend: "airplay", Rooms: rooms, Playlist: "--live", Volume: &volume, Shuffle: shuffle}
		if got.ExitCode != 0 || got.Stderr != "" || json.Unmarshal([]byte(got.Stdout), &wrapper) != nil || !wrapper.OK || !reflect.DeepEqual(wrapper.Plan, want) {
			t.Fatalf("want %+v, got %+v", want, got)
		}
	}
	check([]string{"Den", "Office"}, 32, nil)
	cli.saveSetting(t, "aliases.mix.rooms", "Kitchen", "Patio")
	cli.saveSetting(t, "aliases.mix.volume", "0")
	cli.saveSetting(t, "aliases.mix.shuffle", "false")
	check([]string{"Kitchen", "Patio"}, 0, boolPtr(false))
	cli.saveSetting(t, "aliases.mix.volume", "null")
	check([]string{"Kitchen", "Patio"}, 32, boolPtr(false))
	cli.saveSetting(t, "aliases.mix.shuffle", "null")
	cli.saveSetting(t, "aliases.mix.rooms", "Study")
	check([]string{"Study"}, 32, nil)
	if got := cli.run(t, "config", "set", "aliases.mix.rooms", "Dining Room", " "); got.ExitCode != 2 {
		t.Fatal(got)
	}
	check([]string{"Study"}, 32, nil)
}

func TestSavedNativeMappings(t *testing.T) {
	cli := newCLIHarness(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	if err := os.WriteFile(log, nil, 0600); err != nil {
		t.Fatal(err)
	}
	// Keep even the optional Now Playing observation inside the fixture.
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	const shortcut = "#!/bin/sh\nprintf '%s %s\\n' \"$1\" \"$2\" >> \"$CALL_LOG\"\n[ \"$2\" != 'Fail here' ]\n"
	if err := os.WriteFile(filepath.Join(dir, "shortcuts"), []byte(shortcut), 0700); err != nil {
		t.Fatal(err)
	}
	cli.env = append(cli.env, "PATH="+dir, "CALL_LOG="+log)
	cli.saveSetting(t, "native.playlists.Home Office.Deep Focus", "Play Focus")
	cli.saveSetting(t, "native.volumeShortcuts.Home Office.0", "Mute Office")
	cli.saveSetting(t, "native.playlists.Den.Deep Focus", "Play Den")
	cli.saveSetting(t, "defaults.backend", "native")
	check := func(want string) {
		t.Helper()
		if data, err := os.ReadFile(log); err != nil || string(data) != want {
			t.Fatalf("calls=%q want %q err=%v", data, want, err)
		}
	}
	play := func(rooms ...string) cliResult {
		t.Helper()
		args := []string{"play", "--playlist", "Deep Focus", "--json"}
		for _, room := range rooms {
			args = append(args, "--room", room)
		}
		return cli.run(t, args...)
	}
	requireCommandError(t, play("Home Office", "Missing"), 1, "GENERIC_ERROR", "Missing", "Deep Focus")
	check("")
	if got := play("Home Office", "Den"); got.ExitCode != 0 {
		t.Fatal(got)
	}
	const both = "run Play Focus\nrun Play Den\n"
	check(both)
	requireCommandError(t, cli.run(t, "volume", "1", "Home Office", "--json"), 1, "GENERIC_ERROR", "value=1")
	check(both)
	if got := cli.run(t, "volume", "0", "Home Office", "--json"); got.ExitCode != 0 {
		t.Fatal(got)
	}
	const muted = both + "run Mute Office\n"
	check(muted)
	cli.saveSetting(t, "native.playlists.Kitchen.Deep Focus", "Fail here")
	requireCommandError(t, play("Den", "Kitchen", "Home Office"), 4, "OUTCOME_UNCERTAIN", "uncertain")
	check(muted + "run Play Den\nrun Fail here\n")
}
