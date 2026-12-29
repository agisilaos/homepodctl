package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
)

// Only observe after every mutation succeeded. Music may still be switching
// playlists or outputs, so allow one fresh read without replaying the action.
func observeAirPlay(parent context.Context, out *actionResult) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	out.Confirmation = "unconfirmed"
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(200 * time.Millisecond):
			}
		}
		if ctx.Err() != nil {
			out.ConfirmationReason = observationFailure(ctx.Err())
			return
		}
		np, err := observePlayRequest(ctx, out.Rooms)
		out.NowPlaying = nil
		if np.PlayerState != "" {
			out.NowPlaying = &np
		}
		if ctx.Err() != nil {
			out.ConfirmationReason = observationFailure(ctx.Err())
			return
		}
		// A route read can fail after Music returned valid player details.
		if err != nil && out.NowPlaying == nil {
			out.ConfirmationReason = observationFailure(err)
			return
		}
		out.ConfirmationReason = playbackMismatch(np, out.PlaylistID, out.Rooms, err)
		if out.ConfirmationReason == "" {
			out.Confirmation = "confirmed"
			return
		}
		if err != nil {
			return
		}
	}
}

func observePlayRequest(ctx context.Context, rooms []string) (music.NowPlaying, error) {
	if len(rooms) == 0 {
		return playbackApp.PlayerDetails(ctx)
	}
	snapshot, err := playbackApp.Snapshot(ctx)
	return snapshot.NowPlaying, err
}

func observationFailure(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "Music observation timed out"
	case errors.Is(err, context.Canceled):
		return "Music observation was canceled"
	default:
		return "Music playback state was unavailable"
	}
}

func playbackMismatch(np music.NowPlaying, id string, rooms []string, deviceErr error) string {
	switch {
	case np.PlayerState != "playing":
		return "Music is not playing"
	case strings.TrimSpace(np.PlaylistID) == "":
		return "Music did not report a playlist ID"
	case !strings.EqualFold(strings.TrimSpace(np.PlaylistID), strings.TrimSpace(id)):
		return "Music is playing a different playlist"
	case len(rooms) > 0 && deviceErr != nil:
		return "Music could not report selected outputs"
	case len(rooms) > 0 && !sameSelectedRooms(rooms, np.Outputs):
		return "Music selected outputs differ from the requested rooms"
	default:
		return ""
	}
}

func sameSelectedRooms(rooms []string, selected []music.AirPlayDevice) bool {
	wanted := make([]string, 0, len(rooms))
	index := func(name string) int {
		return slices.IndexFunc(wanted, func(room string) bool { return strings.EqualFold(name, room) })
	}
	for _, room := range rooms {
		name := strings.TrimSpace(room)
		if name == "" {
			return false
		}
		if index(name) < 0 {
			wanted = append(wanted, name)
		}
	}
	for _, device := range selected {
		i := index(strings.TrimSpace(device.Name))
		if i < 0 {
			return false
		}
		wanted = slices.Delete(wanted, i, i+1)
	}
	return len(wanted) == 0
}
