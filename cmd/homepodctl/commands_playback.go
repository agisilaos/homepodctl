package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

// Resolve an ID before changing playback settings. Use the same
// normalized ID for the lookup and playback; later backend failures can still
// leave earlier settings applied.
func resolveExistingPlaylistID(ctx context.Context, id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("playlist persistent ID is required")
	}
	if _, err := findPlaylistNameByID(ctx, id); err != nil {
		return "", err
	}
	return id, nil
}

func setVolumeForRooms(ctx context.Context, rooms []string, value int) error {
	for _, room := range rooms {
		if err := playbackApp.SetVolume(ctx, room, value); err != nil {
			return err
		}
	}
	return nil
}

func resolveNativePlaylistShortcut(cfg *native.Config, room, playlist string) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("native backend requires config")
	}
	shortcut := cfg.Native.Playlists[room][playlist]
	if strings.TrimSpace(shortcut) == "" {
		return "", fmt.Errorf("no native mapping for room=%q playlist=%q", room, playlist)
	}
	return shortcut, nil
}

func resolveNativeVolumeShortcut(cfg *native.Config, room string, value int) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("native backend requires config")
	}
	shortcut := cfg.Native.VolumeShortcuts[room][fmt.Sprint(value)]
	if strings.TrimSpace(shortcut) == "" {
		return "", fmt.Errorf("no native volume mapping for room=%q value=%d", room, value)
	}
	return shortcut, nil
}

func resolveAndRunNativeShortcuts(ctx context.Context, rooms []string, resolve func(string) (string, error)) error {
	shortcuts := make([]string, len(rooms))
	for i, room := range rooms {
		shortcut, err := resolve(room)
		if err != nil {
			return err
		}
		shortcuts[i] = shortcut
	}

	// Resolve every mapping before execution; runtime failures can still leave
	// earlier Shortcuts applied.
	for _, shortcut := range shortcuts {
		if err := runNativeShortcut(ctx, shortcut); err != nil {
			return err
		}
	}
	return nil
}

func runNativePlaylistShortcuts(ctx context.Context, cfg *native.Config, rooms []string, playlist string) error {
	return resolveAndRunNativeShortcuts(ctx, rooms, func(room string) (string, error) {
		return resolveNativePlaylistShortcut(cfg, room, playlist)
	})
}

func runNativeVolumeShortcuts(ctx context.Context, cfg *native.Config, rooms []string, value int) error {
	return resolveAndRunNativeShortcuts(ctx, rooms, func(room string) (string, error) {
		return resolveNativeVolumeShortcut(cfg, room, value)
	})
}

func inferSelectedOutputs(ctx context.Context) []string {
	np, err := playbackApp.NowPlaying(ctx)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var rooms []string
	for _, o := range np.Outputs {
		name := strings.TrimSpace(o.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		rooms = append(rooms, name)
	}
	return rooms
}

func destinationRooms(flags parsedArgs, positionals, defaults []string) []string {
	if rooms := flags.strings("room"); len(rooms) > 0 {
		return slices.Clone(rooms)
	}
	if len(positionals) > 0 {
		return slices.Clone(positionals)
	}
	return slices.Clone(defaults)
}

// A follow-up observation failure does not invalidate a completed action.
func bestEffortNowPlaying(ctx context.Context) *music.NowPlaying {
	np, err := playbackApp.NowPlaying(ctx)
	if err != nil {
		return nil
	}
	return &np
}
