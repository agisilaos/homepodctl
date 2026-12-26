package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

// setupPlaylistSuggestions returns a bounded, stable selection without changing
// the discovery result. A playlist needs both its display name and persistent ID
// to be useful in setup's suggested commands.
func setupPlaylistSuggestions(playlists []music.UserPlaylist) []music.UserPlaylist {
	valid := make([]music.UserPlaylist, 0, len(playlists))
	for _, playlist := range playlists {
		if usableSetupPlaylist(playlist) {
			valid = append(valid, playlist)
		}
	}
	sort.SliceStable(valid, func(i, j int) bool {
		left, right := strings.ToLower(valid[i].Name), strings.ToLower(valid[j].Name)
		if left != right {
			return left < right
		}
		if valid[i].Name != valid[j].Name {
			return valid[i].Name < valid[j].Name
		}
		return valid[i].PersistentID < valid[j].PersistentID
	})
	if len(valid) > 3 {
		valid = valid[:3]
	}
	return valid
}

// Use the same discovery snapshot for the JSON report, warnings and commands.
// An undiscovered default can be intentional, so warnings never undo a save.
func (r *setupResult) addGuidance(previous native.DefaultsConfig, library []music.UserPlaylist, devicesOK, playlistsOK bool) {
	r.Next = []string{"homepodctl status"}
	states := setupRoomStates(r.Devices)
	rooms := checkSetupRooms(r.Defaults.Rooms, previous.Rooms, states, devicesOK)
	nativeBackend := r.Defaults.Backend == "native"
	if nativeBackend {
		r.Next = append(r.Next, "homepodctl help config", "homepodctl config validate")
		r.Warnings = append(r.Warnings, "Native playback requires a Shortcut mapping for each room and exact playlist name. Configure native.playlists as described in the README's Native backend section before playing.")
	} else {
		r.Discovery = &setupDiscovery{Rooms: rooms}
		r.Discovery.Playlist, r.Playlists = checkSetupPlaylist(r.Defaults.PlaylistID, library, playlistsOK)
		if warning := r.playlistWarning(previous.PlaylistID); warning != "" {
			r.Warnings = append(r.Warnings, warning)
		}
	}

	roomsReady := devicesOK
	if !devicesOK {
		r.Next = append(r.Next, "homepodctl devices", "homepodctl doctor --json")
	} else {
		for _, room := range rooms {
			if warning := room.warning(); warning != "" {
				roomsReady = false
				r.Warnings = append(r.Warnings, warning)
			}
		}
	}
	if devicesOK && !roomsReady {
		r.Next = append(r.Next, "homepodctl devices")
		if nativeBackend {
			r.Warnings = append(r.Warnings, "Update default rooms with homepodctl setup --backend native --room <name>.")
		} else {
			r.Next = append(r.Next, "homepodctl setup --choose")
			r.Warnings = append(r.Warnings, "Check names with homepodctl devices. Run homepodctl setup --choose. For scripts, use homepodctl setup --no-input --strict --room <name> and repeat --room for every room to keep.")
		}
	}
	if nativeBackend {
		return
	}

	// A suggested destination is explicit in the example, never a saved room.
	if devicesOK && len(rooms) == 0 {
		r.suggestedRoom = suggestedSetupRoom(r.Devices, states)
		if r.suggestedRoom != "" {
			r.Next = append(r.Next, "homepodctl setup --room="+shellArrayLiteral([]string{r.suggestedRoom}))
		} else {
			roomsReady = false
			r.Warnings = append(r.Warnings, "No available destination with a unique name was discovered. Check device availability and give destinations distinct names before selecting default rooms.")
			r.Next = append(r.Next, "homepodctl devices", "homepodctl doctor --json")
		}
	}

	playlistState := r.Discovery.Playlist.State
	if len(r.Playlists) == 0 || (playlistState != "found" && playlistState != "unset") {
		r.Next = append(r.Next, "homepodctl playlists")
		if r.Defaults.PlaylistID != "" && !slices.Contains(r.Next, "homepodctl setup --choose") {
			r.Next = append(r.Next, "homepodctl setup --choose")
		}
		return
	}
	if !roomsReady {
		return
	}
	suffix := ""
	if r.suggestedRoom != "" {
		suffix = " --room=" + shellArrayLiteral([]string{r.suggestedRoom})
	}
	if playlistState == "found" {
		r.Next = append([]string{"homepodctl play" + suffix}, r.Next...)
		return
	}
	for _, playlist := range r.Playlists {
		r.Next = append(r.Next, "homepodctl play --backend airplay --playlist-id="+shellArrayLiteral([]string{playlist.PersistentID})+suffix)
	}
}

func (room setupRoom) warning() string {
	var issue string
	switch room.State {
	case "missing":
		issue = "was not discovered."
	case "ambiguous":
		issue = "matches multiple devices. Give the devices distinct names."
	case "unavailable":
		issue = "is unavailable."
	default:
		return ""
	}
	if room.PreviouslySaved {
		return fmt.Sprintf("Default room %q %s Kept the saved preference.", room.Name, issue)
	}
	return fmt.Sprintf("Saved room %q, but it %s", room.Name, issue)
}

func (r setupResult) playlistWarning(previous string) string {
	id := r.Defaults.PlaylistID
	verb := "Saved"
	if id == previous {
		verb = "Kept"
	}
	switch r.Discovery.Playlist.State {
	case "unnamed":
		return fmt.Sprintf("%s playlist ID %q, but the playlist has a blank name. Rename it in Music or choose a named playlist with homepodctl setup --choose or homepodctl setup --no-input --strict --playlist-id <id>.", verb, id)
	case "missing":
		recovery := "Run homepodctl playlists, then use homepodctl setup --choose or homepodctl setup --no-input --strict --playlist-id <id>."
		if id == previous {
			return fmt.Sprintf("Default playlist ID %q was not found in the library. Kept the saved preference. %s", id, recovery)
		}
		return fmt.Sprintf("Saved playlist ID %q, but it was not found in the library. %s", id, recovery)
	case "unchecked":
		return fmt.Sprintf("%s playlist ID %q. Could not verify it because playlist discovery failed. Run homepodctl setup after restoring library access.", verb, id)
	default:
		return ""
	}
}

func suggestedSetupRoom(devices []music.AirPlayDevice, states map[string]string) string {
	// Prefer a HomePod, then other outputs, then the Mac.
	rank := make(map[string]int)
	var candidates []string
	for _, device := range devices {
		if states[device.Name] != "available" || strings.TrimSpace(device.Name) == "" {
			continue
		}
		candidates = append(candidates, device.Name)
		kind := strings.ToLower(strings.TrimSpace(device.Kind))
		switch {
		case strings.Contains(kind, "homepod"):
			rank[device.Name] = 0
		case kind == "computer":
			rank[device.Name] = 2
		default:
			rank[device.Name] = 1
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if rank[a] != rank[b] {
			return rank[a] < rank[b]
		}
		if strings.ToLower(a) != strings.ToLower(b) {
			return strings.ToLower(a) < strings.ToLower(b)
		}
		return a < b
	})
	return candidates[0]
}
