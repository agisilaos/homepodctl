package main

import (
	"context"
	"fmt"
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
	if err := printDevicesTable(os.Stdout, devs, plain); err != nil {
		die(&stdoutError{cause: err, code: exitGeneric})
	}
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

	playlists, err := music.ListUserPlaylists(ctx, query, limit)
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
	if !plain {
		fmt.Fprintln(checkedOutput{os.Stdout}, "PERSISTENT_ID\tNAME")
	}
	for _, p := range playlists {
		fmt.Fprintf(checkedOutput{os.Stdout}, "%s\t%s\n", p.PersistentID, p.Name)
	}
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
		path, _ := native.ConfigPath()
		if path != "" {
			if _, err := os.Stat(path); err != nil {
				fmt.Fprintf(checkedOutput{os.Stdout}, "No aliases configured. Run `homepodctl config-init` to create %s\n", path)
				return
			}
		}
		fmt.Fprintln(checkedOutput{os.Stdout}, "No aliases configured in config.json")
		return
	}
	if jsonOut {
		writeJSON(rows)
		return
	}
	if err := printAliasesTable(os.Stdout, rows, plain); err != nil {
		die(&stdoutError{cause: err, code: exitGeneric})
	}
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
		path, _ := native.ConfigPath()
		if path != "" {
			if _, err := os.Stat(path); err != nil {
				die(usageErrf("unknown alias: %q (no config found; run `homepodctl config-init` to create %s)", aliasName, path))
			}
		}
		die(usageErrf("unknown alias: %q (run `homepodctl aliases` or edit config.json)", aliasName))
	}
	backend, rooms := aliasDestination(a, cfg.Defaults)
	if a.Shortcut != "" {
		if !opts.DryRun {
			if err := native.RunShortcut(ctx, a.Shortcut); err != nil {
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
	switch backend {
	case "airplay":
		if len(rooms) == 0 {
			die(fmt.Errorf("alias %q requires rooms (set defaults.rooms or alias.rooms)", aliasName))
		}
		volume := a.Volume
		if volume == nil {
			volume = cfg.Defaults.Volume
		}
		if opts.DryRun {
			writeActionOutput("run", opts.JSON, opts.Plain, actionResult{
				DryRun:     true,
				Backend:    backend,
				Rooms:      rooms,
				Playlist:   a.Playlist,
				PlaylistID: a.PlaylistID,
				Volume:     volume,
				Shuffle:    a.Shuffle,
			})
			return
		}
		id := a.PlaylistID
		if id != "" {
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
		writeActionOutput("run", opts.JSON, opts.Plain, actionResult{
			Backend: backend, Rooms: rooms, PlaylistID: a.PlaylistID, Volume: volume, Shuffle: a.Shuffle,
			NowPlaying: bestEffortNowPlaying(ctx),
		})
	case "native":
		if len(rooms) == 0 {
			die(fmt.Errorf("alias %q requires rooms (set defaults.rooms or alias.rooms)", aliasName))
		}
		if a.Playlist == "" && a.PlaylistID == "" {
			die(fmt.Errorf("alias %q requires playlist (native mapping is per room+playlist)", aliasName))
		}
		name := a.Playlist
		if opts.DryRun {
			if name == "" {
				name = a.PlaylistID
			}
			writeActionOutput("run", opts.JSON, opts.Plain, actionResult{
				DryRun:   true,
				Backend:  backend,
				Rooms:    rooms,
				Playlist: name,
			})
			return
		}
		if name == "" {
			name, err = findPlaylistNameByID(ctx, a.PlaylistID)
			if err != nil {
				die(err)
			}
		}
		if err := runNativePlaylistShortcuts(ctx, cfg, rooms, name); err != nil {
			die(fmt.Errorf("%w (edit config)", err))
		}
		writeActionOutput("run", opts.JSON, opts.Plain, actionResult{
			DryRun:   opts.DryRun,
			Backend:  backend,
			Rooms:    rooms,
			Playlist: name,
		})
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
