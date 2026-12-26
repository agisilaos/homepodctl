package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/agisilaos/homepodctl/internal/native"
)

func (r setupResult) printSummary(out io.Writer, previous native.DefaultsConfig) {
	playlist := r.Discovery.Playlist
	rooms := r.Defaults.Rooms
	roomVerb, playlistVerb := "Saved", "Saved"
	if slices.Equal(previous.Rooms, rooms) {
		roomVerb = "Kept"
	}
	if previous.PlaylistID == r.Defaults.PlaylistID {
		playlistVerb = "Kept"
	}
	if len(rooms) == 0 && playlist.State == "unset" {
		fmt.Fprintln(out, "No default rooms or playlist saved.")
		if r.suggestedRoom != "" {
			fmt.Fprintln(out, "Run homepodctl setup --choose to save defaults.")
		}
		return
	}
	if len(rooms) > 0 && playlist.State == "found" && roomVerb == playlistVerb {
		fmt.Fprintf(out, "%s %q for %s.\n", playlistVerb, playlist.Name, setupRoomNames(rooms))
	} else {
		if len(rooms) == 1 {
			fmt.Fprintf(out, "%s %q as the default room.\n", roomVerb, rooms[0])
		} else if len(rooms) > 1 {
			fmt.Fprintf(out, "%s %s as default rooms.\n", roomVerb, setupRoomNames(rooms))
		}
		if playlist.State == "found" {
			fmt.Fprintf(out, "%s %q as the default playlist.\n", playlistVerb, playlist.Name)
		}
	}
	if len(rooms) == 0 {
		fmt.Fprintln(out, "No default rooms selected. Without --room, play uses Music's current outputs when available.")
		if r.suggestedRoom != "" {
			fmt.Fprintln(out, "To save rooms, run homepodctl setup --choose.")
		}
	}
	if playlist.State == "unset" {
		fmt.Fprintln(out, "No default playlist selected.")
		if r.DeviceError == "" && len(r.Playlists) > 0 {
			fmt.Fprintln(out, "To use homepodctl play on its own, pick a playlist with homepodctl setup --choose.")
		}
	}
	if len(rooms) > 0 && playlist.State == "found" && r.OK && len(r.Warnings) == 0 {
		fmt.Fprintln(out, "Playback is unchanged. Preview with homepodctl play --dry-run.")
	}
}

func setupRoomNames(names []string) string {
	quoted := quotedRoomNames(names)
	if len(quoted) < 2 {
		return strings.Join(quoted, "")
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + " and " + quoted[len(quoted)-1]
}
