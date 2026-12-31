package native

import (
	"errors"
	"unicode/utf8"
)

// JSON encoding silently replaces malformed bytes, even in map keys.
// Check text only. Semantic validation belongs to the command making the edit.
func configTextError(c *Config) error {
	if !utf8.ValidString(c.Defaults.Backend) || !utf8.ValidString(c.Defaults.PlaylistID) || !validRoomsText(c.Defaults.Rooms) {
		return errors.New("invalid UTF-8 in defaults")
	}
	for key, a := range c.Aliases {
		if !utf8.ValidString(key) || !utf8.ValidString(a.Backend) || !validRoomsText(a.Rooms) ||
			!utf8.ValidString(a.Playlist) || !utf8.ValidString(a.PlaylistID) || !utf8.ValidString(a.Shortcut) {
			return errors.New("invalid UTF-8 in aliases")
		}
	}
	if !validMappingText(c.Native.Playlists) {
		return errors.New("invalid UTF-8 in native.playlists")
	}
	if !validMappingText(c.Native.VolumeShortcuts) {
		return errors.New("invalid UTF-8 in native.volumeShortcuts")
	}
	return nil
}

func validRoomsText(rooms []string) bool {
	for _, r := range rooms {
		if !utf8.ValidString(r) {
			return false
		}
	}
	return true
}

func validMappingText(mappings map[string]map[string]string) bool {
	for room, entries := range mappings {
		if !utf8.ValidString(room) {
			return false
		}
		for key, value := range entries {
			if !utf8.ValidString(key) || !utf8.ValidString(value) {
				return false
			}
		}
	}
	return true
}
