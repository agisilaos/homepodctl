package main

import (
	"context"
	"strings"

	"github.com/agisilaos/homepodctl/internal/native"
)

func cmdOut(ctx context.Context, cfg *native.Config, args []string) {
	if len(args) < 1 {
		die(usageErrf("usage: homepodctl out <list|set> [args]"))
	}
	switch args[0] {
	case "list":
		listDevices(ctx, parseFlagOnlyArgs("out list", args[1:]))
	case "set":
		flags, positionals, err := parseArgs("out set", args[1:])
		if err != nil {
			die(err)
		}
		opts, err := parseOutputOptions(flags)
		if err != nil {
			die(err)
		}
		backend := strings.TrimSpace(flags.string("backend"))
		if backend == "" {
			backend = "airplay"
		}
		if backend != "airplay" {
			die(usageErrf("out set only supports backend=airplay (got %q)", backend))
		}
		rooms := destinationRooms(flags, positionals, cfg.Defaults.Rooms)
		if len(rooms) == 0 {
			die(usageErrf("no rooms provided (usage: homepodctl out set --room <name> [--room <name> ...]; tip: run `homepodctl devices` to list names)"))
		}
		debugf("out set: backend=%s rooms=%v", backend, rooms)
		out := actionResult{DryRun: opts.DryRun, Backend: backend, Rooms: rooms}
		if !opts.DryRun {
			if err := playbackApp.SetRoute(ctx, rooms); err != nil {
				die(err)
			}
			out.NowPlaying = bestEffortNowPlaying(ctx)
		}
		writeActionOutput("out.set", opts.JSON, opts.Plain, out)
	default:
		die(usageErrf("usage: homepodctl out <list|set> [args]"))
	}
}
