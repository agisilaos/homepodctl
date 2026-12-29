package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/agisilaos/homepodctl/internal/native"
)

func validateConfigValues(cfg *native.Config) []string {
	var issues []string
	if cfg.Defaults.Backend != "" && !validBackend(cfg.Defaults.Backend) {
		issues = append(issues, fmt.Sprintf("defaults.backend must be airplay|native, got %q", cfg.Defaults.Backend))
	}
	if cfg.Defaults.Volume != nil && (*cfg.Defaults.Volume < 0 || *cfg.Defaults.Volume > 100) {
		issues = append(issues, fmt.Sprintf("defaults.volume must be 0..100, got %d", *cfg.Defaults.Volume))
	}
	issues = appendRoomIssues(issues, "defaults", cfg.Defaults.Rooms)
	for _, name := range slices.Sorted(maps.Keys(cfg.Aliases)) {
		a := cfg.Aliases[name]
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "aliases key must be non-empty")
		}
		if a.Backend != "" && !validBackend(a.Backend) {
			issues = append(issues, fmt.Sprintf("aliases.%s.backend must be airplay|native, got %q", name, a.Backend))
		}
		issues = appendRoomIssues(issues, "aliases."+name, a.Rooms)
		if a.Volume != nil && (*a.Volume < 0 || *a.Volume > 100) {
			issues = append(issues, fmt.Sprintf("aliases.%s.volume must be 0..100, got %d", name, *a.Volume))
		}
	}
	for _, room := range slices.Sorted(maps.Keys(cfg.Native.Playlists)) {
		mappings := cfg.Native.Playlists[room]
		if strings.TrimSpace(room) == "" {
			issues = append(issues, "native.playlists room key must be non-empty")
		}
		for _, playlist := range slices.Sorted(maps.Keys(mappings)) {
			shortcut := mappings[playlist]
			if strings.TrimSpace(playlist) == "" {
				issues = append(issues, fmt.Sprintf("native.playlists.%s playlist key must be non-empty", room))
			}
			if strings.TrimSpace(shortcut) == "" {
				issues = append(issues, fmt.Sprintf("native.playlists.%s.%s shortcut must be non-empty", room, playlist))
			}
		}
	}
	for _, room := range slices.Sorted(maps.Keys(cfg.Native.VolumeShortcuts)) {
		mappings := cfg.Native.VolumeShortcuts[room]
		if strings.TrimSpace(room) == "" {
			issues = append(issues, "native.volumeShortcuts room key must be non-empty")
		}
		for _, volStr := range slices.Sorted(maps.Keys(mappings)) {
			shortcut := mappings[volStr]
			n, err := strconv.Atoi(volStr)
			if err != nil || n < 0 || n > 100 {
				issues = append(issues, fmt.Sprintf("native.volumeShortcuts.%s.%s key must be 0..100", room, volStr))
			}
			if strings.TrimSpace(shortcut) == "" {
				issues = append(issues, fmt.Sprintf("native.volumeShortcuts.%s.%s shortcut must be non-empty", room, volStr))
			}
		}
	}
	return issues
}

func appendRoomIssues(issues []string, path string, rooms []string) []string {
	for i, room := range rooms {
		if strings.TrimSpace(room) == "" {
			issues = append(issues, fmt.Sprintf("%s.rooms[%d] must be non-empty", path, i))
		}
	}
	return issues
}

func unsupportedConfigPath(key string) error {
	group, _, _ := strings.Cut(key, ".")
	hint := "see homepodctl help config"
	switch group {
	case "defaults":
		hint = "use defaults.<field> with backend, playlistId, rooms, shuffle or volume"
	case "aliases":
		hint = "use aliases.<name>.<field> with backend, playlist, playlistId, rooms, shortcut, shuffle or volume"
		if strings.Count(key, ".") > 2 {
			hint = "edit names containing dots directly in config.json"
		}
	case "native":
		hint = "use native.playlists.<room>.<playlist> or native.volumeShortcuts.<room>.<0-100>"
		if strings.Count(key, ".") > 3 {
			hint = "edit names containing dots directly in config.json"
		}
	}
	return usageErrf("unsupported config path %q (%s)", key, hint)
}

func configAliasName(key string, parts []string) (string, error) {
	if len(parts) != 3 {
		return "", unsupportedConfigPath(key)
	}
	name := strings.TrimSpace(parts[1])
	if name == "" {
		return "", usageErrf("alias name must be non-empty in path %q", key)
	}
	return name, nil
}

func optionalSetting[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}

func getConfigPathValue(cfg *native.Config, key string) (any, error) {
	switch key {
	case "defaults.backend":
		return cfg.Defaults.Backend, nil
	case "defaults.playlistId":
		return cfg.Defaults.PlaylistID, nil
	case "defaults.shuffle":
		return cfg.Defaults.Shuffle, nil
	case "defaults.volume":
		return optionalSetting(cfg.Defaults.Volume), nil
	case "defaults.rooms":
		return append([]string(nil), cfg.Defaults.Rooms...), nil
	}

	parts := strings.Split(key, ".")
	if parts[0] == "aliases" {
		aliasName, err := configAliasName(key, parts)
		if err != nil {
			return nil, err
		}
		a, ok := cfg.Aliases[aliasName]
		if !ok {
			return nil, usageErrf("unknown alias %q (list names with homepodctl aliases)", aliasName)
		}
		switch parts[2] {
		case "backend":
			return a.Backend, nil
		case "rooms":
			return append([]string(nil), a.Rooms...), nil
		case "playlist":
			return a.Playlist, nil
		case "playlistId":
			return a.PlaylistID, nil
		case "shuffle":
			return optionalSetting(a.Shuffle), nil
		case "volume":
			return optionalSetting(a.Volume), nil
		case "shortcut":
			return a.Shortcut, nil
		default:
			return nil, unsupportedConfigPath(key)
		}
	}
	if len(parts) >= 4 && parts[0] == "native" && parts[1] == "playlists" {
		if len(parts) != 4 {
			return nil, unsupportedConfigPath(key)
		}
		room := strings.TrimSpace(parts[2])
		playlist := strings.TrimSpace(parts[3])
		if room == "" || playlist == "" {
			return nil, usageErrf("native playlists path must include non-empty room and playlist: %q", key)
		}
		return cfg.Native.Playlists[room][playlist], nil
	}
	if len(parts) >= 4 && parts[0] == "native" && parts[1] == "volumeShortcuts" {
		if len(parts) != 4 {
			return nil, unsupportedConfigPath(key)
		}
		room := strings.TrimSpace(parts[2])
		volumeKey := strings.TrimSpace(parts[3])
		if room == "" || volumeKey == "" {
			return nil, usageErrf("native volumeShortcuts path must include non-empty room and volume: %q", key)
		}
		return cfg.Native.VolumeShortcuts[room][volumeKey], nil
	}
	return nil, unsupportedConfigPath(key)
}

func setConfigPathValue(cfg *native.Config, key string, values []string) error {
	switch key {
	case "defaults.playlistId":
		return setConfigText(&cfg.Defaults.PlaylistID, key, values)
	case "defaults.backend":
		return setConfigBackend(&cfg.Defaults.Backend, key, values)
	case "defaults.shuffle":
		if len(values) != 1 {
			return usageErrf("%s expects exactly 1 value", key)
		}
		value, ok := parseBoolWord(values[0])
		if !ok {
			return usageErrf("%s expects boolean true|false", key)
		}
		cfg.Defaults.Shuffle = value
		return nil
	case "defaults.volume":
		volume, err := configVolume(key, values)
		if err != nil {
			return err
		}
		cfg.Defaults.Volume = volume
		return nil
	case "defaults.rooms":
		rooms, err := configRooms(key, values)
		if err != nil {
			return err
		}
		cfg.Defaults.Rooms = rooms
		return nil
	}

	parts := strings.Split(key, ".")
	if parts[0] == "aliases" {
		aliasName, err := configAliasName(key, parts)
		if err != nil {
			return err
		}
		a := cfg.Aliases[aliasName]
		switch parts[2] {
		case "backend":
			err = setConfigBackend(&a.Backend, key, values)
		case "rooms":
			a.Rooms, err = configRooms(key, values)
		case "playlist":
			err = setConfigText(&a.Playlist, key, values)
		case "playlistId":
			err = setConfigText(&a.PlaylistID, key, values)
		case "shuffle":
			if len(values) != 1 {
				return usageErrf("%s expects exactly 1 value", key)
			}
			v := strings.ToLower(strings.TrimSpace(values[0]))
			if v == "null" {
				a.Shuffle = nil
			} else {
				b, ok := parseBoolWord(v)
				if !ok {
					return usageErrf("%s expects boolean true|false or null", key)
				}
				a.Shuffle = &b
			}
		case "volume":
			a.Volume, err = configVolume(key, values)
		case "shortcut":
			err = setConfigText(&a.Shortcut, key, values)
		default:
			return unsupportedConfigPath(key)
		}
		if err != nil {
			return err
		}
		if cfg.Aliases == nil {
			cfg.Aliases = map[string]native.Alias{}
		}
		cfg.Aliases[aliasName] = a
		return nil
	}
	if len(parts) >= 4 && parts[0] == "native" && parts[1] == "playlists" {
		if len(parts) != 4 {
			return unsupportedConfigPath(key)
		}
		if len(values) != 1 {
			return usageErrf("%s expects exactly 1 value", key)
		}
		room := strings.TrimSpace(parts[2])
		playlist := strings.TrimSpace(parts[3])
		shortcut := strings.TrimSpace(values[0])
		if room == "" || playlist == "" || shortcut == "" {
			return usageErrf("%s expects non-empty room, playlist, and shortcut", key)
		}
		cfg.Native.Playlists = setShortcutMapping(cfg.Native.Playlists, room, playlist, shortcut)
		return nil
	}
	if len(parts) >= 4 && parts[0] == "native" && parts[1] == "volumeShortcuts" {
		if len(parts) != 4 {
			return unsupportedConfigPath(key)
		}
		if len(values) != 1 {
			return usageErrf("%s expects exactly 1 value", key)
		}
		room := strings.TrimSpace(parts[2])
		volumeKey := strings.TrimSpace(parts[3])
		shortcut := strings.TrimSpace(values[0])
		n, err := strconv.Atoi(volumeKey)
		if err != nil || n < 0 || n > 100 {
			return usageErrf("%s volume key must be 0..100", key)
		}
		if room == "" || shortcut == "" {
			return usageErrf("%s expects non-empty room and shortcut", key)
		}
		cfg.Native.VolumeShortcuts = setShortcutMapping(cfg.Native.VolumeShortcuts, room, volumeKey, shortcut)
		return nil
	}
	return unsupportedConfigPath(key)
}

func setConfigText(target *string, key string, values []string) error {
	if len(values) != 1 {
		return usageErrf("%s expects exactly 1 value", key)
	}
	*target = strings.TrimSpace(values[0])
	return nil
}

func setConfigBackend(target *string, key string, values []string) error {
	var backend string
	if err := setConfigText(&backend, key, values); err != nil {
		return err
	}
	if !validBackend(backend) {
		return usageErrf("%s must be airplay|native", key)
	}
	*target = backend
	return nil
}

func validBackend(value string) bool { return value == "airplay" || value == "native" }

func configVolume(key string, values []string) (*int, error) {
	if len(values) != 1 {
		return nil, usageErrf("%s expects exactly 1 value", key)
	}
	v := strings.TrimSpace(values[0])
	if v == "null" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 100 {
		return nil, usageErrf("%s expects 0..100 or null", key)
	}
	return &n, nil
}

func configRooms(key string, values []string) ([]string, error) {
	rooms := make([]string, len(values))
	for i, v := range values {
		rooms[i] = strings.TrimSpace(v)
		if rooms[i] == "" {
			return nil, usageErrf("%s values must be non-empty", key)
		}
	}
	return rooms, nil
}

func setShortcutMapping(mappings map[string]map[string]string, room, key, shortcut string) map[string]map[string]string {
	if mappings == nil {
		mappings = make(map[string]map[string]string)
	}
	if mappings[room] == nil {
		mappings[room] = make(map[string]string)
	}
	mappings[room][key] = shortcut
	return mappings
}
