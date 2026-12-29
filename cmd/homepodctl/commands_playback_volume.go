package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/agisilaos/homepodctl/internal/native"
)

func cmdVolume(ctx context.Context, cfg *native.Config, name string, args []string) {
	flags, positionals, err := parseArgs(name, args)
	if err != nil {
		die(err)
	}
	opts, err := parseOutputOptions(flags)
	if err != nil {
		die(err)
	}
	backend := strings.TrimSpace(flags.string("backend"))
	if backend == "" {
		backend = cfg.Defaults.Backend
	}

	value := -1
	if v, ok, err := flags.intStrict("value"); err != nil {
		die(err)
	} else if ok {
		value = v
	} else if v, ok, err := flags.intStrict("volume"); err != nil {
		die(err)
	} else if ok {
		value = v
	} else {
		if len(positionals) == 0 {
			die(usageErrf("usage: homepodctl %s <0-100> [<room> ...] [--backend airplay|native]", name))
		}
		v, err := strconv.Atoi(positionals[0])
		if err != nil {
			die(usageErrf("usage: homepodctl %s <0-100> [<room> ...] [--backend airplay|native]", name))
		}
		value = v
		positionals = positionals[1:]
	}
	if value < 0 || value > 100 {
		die(usageErrf("volume must be 0-100"))
	}

	rooms := destinationRooms(flags, positionals, cfg.Defaults.Rooms)
	if !validBackend(backend) {
		die(usageErrf("unknown backend: %q", backend))
	}
	if backend == "native" {
		if len(rooms) == 0 {
			die(usageErrf("native volume requires a room (pass --room <name> or set defaults.rooms)"))
		}
		for _, room := range rooms {
			if strings.TrimSpace(room) == "" {
				die(usageErrf("native volume requires nonblank room names (check --room and defaults.rooms)"))
			}
		}
	} else if len(rooms) == 0 {
		rooms = inferSelectedOutputs(ctx)
		if len(rooms) == 0 {
			die(usageErrf("no rooms provided (pass room names, use `homepodctl config set defaults.rooms <room>`, or select outputs in Music.app / `homepodctl out set`)"))
		}
	}
	debugf("%s: backend=%s value=%d rooms=%v", name, backend, value, rooms)
	out := actionResult{DryRun: opts.DryRun, Backend: backend, Rooms: rooms, Volume: &value}
	if !opts.DryRun {
		if backend == "airplay" {
			if err := setVolumeForRooms(ctx, rooms, value); err != nil {
				die(err)
			}
		} else if err := runNativeVolumeShortcuts(ctx, cfg, rooms, value); err != nil {
			die(fmt.Errorf("%w (config-native volume is discrete)", err))
		}
		out.NowPlaying = bestEffortNowPlaying(ctx)
	}
	writeActionOutput(name, opts.JSON, opts.Plain, out)
}
