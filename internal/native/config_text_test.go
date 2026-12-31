package native

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestConfigText(t *testing.T) {
	path := isolatedConfigPath(t)
	const bad = "PRIVATE\xff"
	reject := func(cfg *Config, section string) {
		t.Helper()
		err := SaveConfig(cfg)
		var ce *ConfigError
		if !errors.As(err, &ce) || ce.Path != path || ce.Op != "encode" || !strings.Contains(err.Error(), "UTF-8") || !strings.Contains(err.Error(), section) || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatalf("%s: %v", section, err)
		}
	}
	for _, defaults := range []DefaultsConfig{{Backend: bad}, {Rooms: []string{"Den", bad}}, {PlaylistID: bad}} {
		reject(&Config{Defaults: defaults}, "defaults")
	}
	for _, a := range []Alias{{Playlist: bad}, {PlaylistID: bad}, {Backend: bad}, {Rooms: []string{bad}}, {Shortcut: bad}} {
		reject(&Config{Aliases: map[string]Alias{"mix": a}}, "aliases")
	}
	for _, m := range []map[string]map[string]string{{bad: {"Mix": "Go"}}, {"Den": {bad: "Go"}}, {"Den": {"Mix": bad}}} {
		reject(&Config{Native: NativeConfig{Playlists: m}}, "native.playlists")
		reject(&Config{Native: NativeConfig{VolumeShortcuts: m}}, "native.volumeShortcuts")
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created config directory: %v", err)
	}
	good := &Config{Defaults: DefaultsConfig{Backend: "airplay", Rooms: []string{"家�"}}, Aliases: map[string]Alias{"PRIVATE�": {Playlist: "夜🎵"}}, Native: NativeConfig{Playlists: map[string]map[string]string{"家�": {"夜🎵": "Start�"}}, VolumeShortcuts: map[string]map[string]string{}}}
	if err := SaveConfig(good); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfigOptional()
	if err != nil || !reflect.DeepEqual(good, loaded) {
		t.Fatalf("valid text changed: %+v %v", loaded, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	// encoding/json would emit the same JSON key for these two aliases.
	loaded.Aliases[bad] = Alias{Playlist: "Elsewhere"}
	reject(loaded, "aliases")
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("previous config changed: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("mode changed: %v %v", info, err)
	}
}

func TestConfigLoadRejectsCorruptKey(t *testing.T) {
	path := isolatedConfigPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	raw := "{\"aliases\":{\r\n \"月\xffPRIVATE\":{}}}"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfigOptional()
	var ce *ConfigError
	if cfg != nil || !errors.As(err, &ce) || ce.Op != "parse" || ce.Path != path || !strings.Contains(err.Error(), "line 2, byte column 6") || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal(cfg, err)
	}
}
