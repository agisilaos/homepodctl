package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

type setupDiscovery struct {
	Rooms    []setupRoom   `json:"rooms"`
	Playlist setupPlaylist `json:"playlist"`
}

// Only explicitly supplied defaults must resolve. An unrelated saved room
// can be offline while the user changes just the playlist.
func (r setupResult) validateStrict(opts setupOptions) error {
	if !r.Doctor.OK {
		return fmt.Errorf("setup diagnostics failed. No changes saved. Run homepodctl doctor.")
	}
	if !r.OK {
		return fmt.Errorf("device discovery failed: %s. No changes saved. Run homepodctl devices.", r.DeviceError)
	}
	if opts.playlistID != "" && r.Discovery.Playlist.State == "unchecked" {
		return fmt.Errorf("playlist discovery failed: %s. No changes saved. Run homepodctl playlists.", r.PlaylistError)
	}
	var issues []string
	if len(opts.rooms) > 0 {
		var invalid []string
		for _, room := range r.Discovery.Rooms {
			if room.State != "available" {
				invalid = append(invalid, fmt.Sprintf("room %q is %s", room.Name, room.State))
			}
		}
		if len(invalid) > 0 {
			issues = append(issues, strings.Join(invalid, ", ")+". Check homepodctl devices.")
		}
	}
	if opts.playlistID != "" && r.Discovery.Playlist.State != "found" {
		if r.Discovery.Playlist.State == "unnamed" {
			issues = append(issues, fmt.Sprintf("playlist ID %q has a blank name. Rename the playlist in Music or choose a named playlist.", opts.playlistID))
		} else {
			issues = append(issues, fmt.Sprintf("playlist ID %q was not found. Check homepodctl playlists --limit 0.", opts.playlistID))
		}
	}
	if len(issues) > 0 {
		return &native.ConfigError{Op: "validate", Err: fmt.Errorf("%s No changes saved.", strings.Join(issues, " "))}
	}
	return nil
}

type setupPlaylist struct {
	State string `json:"state"`
	Name  string `json:"name,omitempty"`
}

func usableSetupPlaylist(playlist music.UserPlaylist) bool {
	return strings.TrimSpace(playlist.PersistentID) != "" && strings.TrimSpace(playlist.Name) != ""
}

// Match the saved ID as playback does, without rewriting the saved preference.
func checkSetupPlaylist(id string, playlists []music.UserPlaylist, discovered bool) (setupPlaylist, []music.UserPlaylist) {
	id = strings.TrimSpace(id)
	if !discovered {
		if id == "" {
			return setupPlaylist{State: "unset"}, nil
		}
		return setupPlaylist{State: "unchecked"}, nil
	}
	if id == "" {
		return setupPlaylist{State: "unset"}, setupPlaylistSuggestions(playlists)
	}
	state := "missing"
	for _, playlist := range playlists {
		if playlist.PersistentID != id {
			continue
		}
		if usableSetupPlaylist(playlist) {
			return setupPlaylist{State: "found", Name: playlist.Name}, []music.UserPlaylist{playlist}
		}
		state = "unnamed"
	}
	return setupPlaylist{State: state}, setupPlaylistSuggestions(playlists)
}

type setupRoom struct {
	Name            string `json:"name"`
	State           string `json:"state"`
	PreviouslySaved bool   `json:"previouslySaved"`
}

func setupRoomStates(devices []music.AirPlayDevice) map[string]string {
	states := make(map[string]string, len(devices))
	for _, device := range devices {
		switch {
		case states[device.Name] != "":
			states[device.Name] = "ambiguous"
		case device.Available:
			states[device.Name] = "available"
		default:
			states[device.Name] = "unavailable"
		}
	}
	return states
}

func checkSetupRooms(names, previous []string, states map[string]string, discovered bool) []setupRoom {
	rooms := make([]setupRoom, 0, len(names))
	for _, name := range names {
		state := states[name]
		if !discovered {
			state = "unchecked"
		} else if state == "" {
			state = "missing"
		}
		rooms = append(rooms, setupRoom{Name: name, State: state, PreviouslySaved: slices.Contains(previous, name)})
	}
	return rooms
}
