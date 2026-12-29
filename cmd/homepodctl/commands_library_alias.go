package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func cmdDevices(ctx context.Context, args []string) {
	listDevices(ctx, parseFlagOnlyArgs("devices", args))
}

func listDevices(ctx context.Context, flags parsedArgs) {
	jsonOut := flags.boolDefault("json", false)
	includeNetwork := flags.boolDefault("include-network", false)
	plain := flags.boolDefault("plain", false)

	devs, err := playbackApp.Devices(ctx)
	if err != nil {
		die(err)
	}
	if jsonOut {
		if devs == nil {
			devs = []music.AirPlayDevice{}
		}
		if !includeNetwork {
			devs = slices.Clone(devs)
			for i := range devs {
				devs[i].NetworkAddress = ""
			}
		}
		writeJSON(devs)
		return
	}
	checkTableOutput(printDevicesTable(os.Stdout, devs, plain))
}

func cmdPlaylists(ctx context.Context, args []string) {
	flags := parseFlagOnlyArgs("playlists", args)
	query := flags.string("query")
	limit := 50
	// flag.FlagSet accepted Go integer prefixes for this option.
	if n, present, err := flags.intStrictBase("limit", 0); err != nil {
		die(err)
	} else if present {
		limit = n
	}
	jsonOut := flags.boolDefault("json", false)
	plain := flags.boolDefault("plain", false)

	playlists, err := listUserPlaylists(ctx, query, limit)
	if err != nil {
		die(err)
	}
	if jsonOut {
		if playlists == nil {
			playlists = []music.UserPlaylist{}
		}
		writeJSON(playlists)
		return
	}
	if !plain && len(playlists) == 0 {
		if strings.TrimSpace(query) != "" {
			fmt.Fprintln(checkedOutput{os.Stdout}, "No playlists matched. Try a broader --query or omit it.")
		} else {
			fmt.Fprintln(checkedOutput{os.Stdout}, "No user playlists found in Music.app.")
		}
		return
	}
	checkTableOutput(printPlaylistRows(os.Stdout, playlists, plain))
}

func printPlaylistRows(w io.Writer, playlists []music.UserPlaylist, plain bool) error {
	out := strictOutput{w}
	if !plain {
		if _, err := fmt.Fprintln(out, "PERSISTENT_ID\tNAME"); err != nil {
			return err
		}
	}
	for _, p := range playlists {
		if _, err := fmt.Fprintf(out, "%s\t%s\n", textCell(p.PersistentID), textCell(p.Name)); err != nil {
			return err
		}
	}
	return nil
}

func cmdAliases(cfg *native.Config, args []string) {
	flags := parseFlagOnlyArgs("aliases", args)
	jsonOut := flags.boolDefault("json", false)
	plain := flags.boolDefault("plain", false)
	rows := buildAliasRows(cfg)
	if len(rows) == 0 {
		if jsonOut {
			writeJSON([]aliasRow{})
			return
		}
		if path, missing := missingAliasConfig(); missing {
			fmt.Fprintf(checkedOutput{os.Stdout}, "No aliases configured. Run `homepodctl config-init` to create %s\n", path)
			return
		}
		fmt.Fprintln(checkedOutput{os.Stdout}, "No aliases configured in config.json")
		return
	}
	if jsonOut {
		writeJSON(rows)
		return
	}
	checkTableOutput(printAliasesTable(os.Stdout, rows, plain))
}

func missingAliasConfig() (string, bool) {
	path, err := configPath()
	if err != nil || path == "" {
		return "", false
	}
	_, err = os.Lstat(path)
	return path, os.IsNotExist(err)
}

// A Shortcut bypasses playlist selection. Native mappings prefer an exact
// name, while AirPlay gives a pinned ID priority over a search query.
func aliasPlaylistID(a native.Alias, backend string) (string, error) {
	if a.Shortcut != "" || (backend == "native" && a.Playlist != "") {
		return "", nil
	}
	if backend == "airplay" && a.PlaylistID != "" {
		id := strings.TrimSpace(a.PlaylistID)
		if id == "" {
			// A malformed pin must never turn into a search or a route change.
			return "", fmt.Errorf("playlist persistent ID is required")
		}
		return id, nil
	}
	return a.PlaylistID, nil
}

func aliasDestination(a native.Alias, defaults native.DefaultsConfig) (string, []string) {
	backend := a.Backend
	if backend == "" {
		backend = defaults.Backend
	}
	rooms := a.Rooms
	if len(rooms) == 0 {
		rooms = defaults.Rooms
	}
	return backend, rooms
}

func cmdRun(ctx context.Context, cfg *native.Config, args []string) {
	flags, positionals, err := parseArgs("run", args)
	if err != nil {
		die(err)
	}
	if len(positionals) != 1 {
		die(usageErrf("usage: homepodctl run <alias>"))
	}
	opts, err := parseOutputOptions(flags)
	if err != nil {
		die(err)
	}
	aliasName := positionals[0]
	a, ok := cfg.Aliases[aliasName]
	if !ok {
		if path, missing := missingAliasConfig(); missing {
			die(usageErrf("unknown alias: %q (no config found; run `homepodctl config-init` to create %s)", aliasName, path))
		}
		die(usageErrf("unknown alias: %q (run `homepodctl aliases` or edit config.json)", aliasName))
	}
	backend, rooms := aliasDestination(a, cfg.Defaults)
	if a.Shortcut != "" {
		if !opts.DryRun {
			if err := runNativeShortcut(ctx, a.Shortcut); err != nil {
				die(err)
			}
		}
		writeActionOutput("run", opts.JSON, opts.Plain, actionResult{
			DryRun:   opts.DryRun,
			Backend:  backend,
			Rooms:    rooms,
			Shortcut: a.Shortcut,
		})
		return
	}
	playlistID, err := aliasPlaylistID(a, backend)
	if err != nil {
		die(err)
	}
	switch backend {
	case "airplay":
		if len(rooms) == 0 {
			die(fmt.Errorf("alias %q requires rooms (set defaults.rooms or alias.rooms)", aliasName))
		}
		volume := a.Volume
		if volume == nil {
			volume = cfg.Defaults.Volume
		}
		out := actionResult{
			DryRun: opts.DryRun, Backend: backend, Rooms: rooms,
			Playlist: a.Playlist, PlaylistID: playlistID,
			Volume: volume, Shuffle: a.Shuffle,
		}
		if opts.DryRun {
			writeActionOutput("run", opts.JSON, opts.Plain, out)
			return
		}
		id := out.PlaylistID
		if id != "" {
			out.Playlist = "" // The configured query was not used.
			id, err = resolveExistingPlaylistID(ctx, id)
			if err != nil {
				die(err)
			}
		} else if a.Playlist != "" {
			matches, err := searchPlaylists(ctx, a.Playlist)
			if err != nil {
				die(err)
			}
			if len(matches) == 0 {
				die(fmt.Errorf("alias %q playlist %q not found (tip: set playlistId to pin an exact playlist)", aliasName, a.Playlist))
			}
			best := matches[0]
			id = best.PersistentID
			if len(matches) > 1 {
				fmt.Fprintf(os.Stderr, "picked %q (%s) for alias %q (set playlistId to pin)\n", best.Name, best.PersistentID, aliasName)
			}
		}
		if err := playbackApp.SetRoute(ctx, rooms); err != nil {
			die(err)
		}
		if volume != nil {
			if err := setVolumeForRooms(ctx, rooms, *volume); err != nil {
				die(err)
			}
		}
		if a.Shuffle != nil {
			if err := setShuffle(ctx, *a.Shuffle); err != nil {
				die(err)
			}
		}
		if id != "" {
			if err := playPlaylistByID(ctx, id); err != nil {
				die(err)
			}
		}
		out.PlaylistID = id
		out.NowPlaying = bestEffortNowPlaying(ctx)
		writeActionOutput("run", opts.JSON, opts.Plain, out)
	case "native":
		if len(rooms) == 0 {
			die(fmt.Errorf("alias %q requires rooms (set defaults.rooms or alias.rooms)", aliasName))
		}
		if a.Playlist == "" && a.PlaylistID == "" {
			die(fmt.Errorf("alias %q requires playlist (native mapping is per room+playlist)", aliasName))
		}
		out := actionResult{
			DryRun: opts.DryRun, Backend: backend, Rooms: rooms,
			Playlist: a.Playlist, PlaylistID: playlistID,
		}
		if opts.DryRun {
			if out.Playlist == "" {
				out.Playlist = out.PlaylistID // Preserve the existing preview label.
			}
		} else {
			if out.Playlist == "" {
				out.Playlist, err = findPlaylistNameByID(ctx, out.PlaylistID)
				if err != nil {
					die(err)
				}
			}
			if err := runNativePlaylistShortcuts(ctx, cfg, rooms, out.Playlist); err != nil {
				die(fmt.Errorf("%w (edit config)", err))
			}
		}
		writeActionOutput("run", opts.JSON, opts.Plain, out)
	default:
		die(fmt.Errorf("unknown backend in alias %q: %q", aliasName, backend))
	}
}

func cmdNativeRun(ctx context.Context, args []string) {
	flags := parseFlagOnlyArgs("native-run", args)
	shortcutName := flags.string("shortcut")
	jsonOut := flags.boolDefault("json", false)
	dryRun := flags.boolDefault("dry-run", false)

	if strings.TrimSpace(shortcutName) == "" {
		die(usageErrf("--shortcut is required"))
	}
	if !dryRun {
		if err := runNativeShortcut(ctx, shortcutName); err != nil {
			die(err)
		}
	}
	if jsonOut {
		writeJSON(actionResult{
			OK:       true,
			Action:   "native-run",
			DryRun:   dryRun,
			Shortcut: shortcutName,
		})
	} else if dryRun && !quiet {
		fmt.Fprintf(checkedOutput{os.Stdout}, "dry-run action=native-run shortcut=%q\n", shortcutName)
	}
}

func cmdConfigInit() {
	path, created, err := native.EnsureConfig()
	if err != nil {
		die(err)
	}
	if quiet {
		return
	}
	if created {
		fmt.Fprintf(checkedOutput{os.Stdout}, "Wrote %s\n", path)
	} else {
		fmt.Fprintf(checkedOutput{os.Stdout}, "Existing config unchanged: %s\n", path)
	}
}
