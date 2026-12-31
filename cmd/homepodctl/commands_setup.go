package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

type setupResult struct {
	OK            bool                  `json:"ok"`
	ConfigPath    string                `json:"configPath"`
	ConfigUpdated bool                  `json:"configUpdated"`
	Defaults      native.DefaultsConfig `json:"defaults"`
	Discovery     *setupDiscovery       `json:"discovery,omitempty"`
	Doctor        doctorReport          `json:"doctor"`
	Devices       []music.AirPlayDevice `json:"devices,omitempty"`
	DeviceError   string                `json:"deviceError,omitempty"`
	Playlists     []music.UserPlaylist  `json:"playlists,omitempty"`
	PlaylistError string                `json:"playlistError,omitempty"`
	Warnings      []string              `json:"warnings,omitempty"`
	Next          []string              `json:"next"`
	suggestedRoom string
}

type setupOptions struct {
	backend    string
	rooms      []string
	playlistID string
	jsonOut    bool
	choose     bool
	noInput    bool
	strict     bool
}

func parseSetupOptions(args []string) (setupOptions, error) {
	flags, positionals, err := parseArgs("setup", args)
	if err != nil {
		return setupOptions{}, err
	}
	if len(positionals) != 0 {
		return setupOptions{}, usageErrf("usage: homepodctl setup [--backend airplay|native] [--room <name> ...] [--playlist-id <id>] [--choose | --strict] [--json] [--no-input]")
	}
	jsonOut, _, err := flags.boolStrict("json")
	if err != nil {
		return setupOptions{}, err
	}
	noInput, _, err := flags.boolStrict("no-input")
	if err != nil {
		return setupOptions{}, err
	}
	choose, _, err := flags.boolStrict("choose")
	if err != nil {
		return setupOptions{}, err
	}
	strict, _, err := flags.boolStrict("strict")
	if err != nil {
		return setupOptions{}, err
	}
	opts := setupOptions{
		backend:    strings.TrimSpace(flags.string("backend")),
		rooms:      flags.strings("room"),
		playlistID: strings.TrimSpace(flags.string("playlist-id")),
		jsonOut:    jsonOut,
		choose:     choose,
		noInput:    noInput,
		strict:     strict,
	}
	if !utf8.ValidString(opts.playlistID) {
		return setupOptions{}, usageErrf("setup --playlist-id must be valid UTF-8")
	}
	if flags.has("playlist-id") && opts.playlistID == "" {
		return setupOptions{}, usageErrf("setup --playlist-id must be non-empty; use config set defaults.playlistId \"\" to clear a saved playlist")
	}
	if opts.choose && (opts.noInput || opts.jsonOut || quiet) {
		return setupOptions{}, usageErrf("setup --choose cannot be combined with --no-input, --json, or --quiet. " + setupScriptHint)
	}
	if opts.choose && opts.backend == "native" {
		return setupOptions{}, usageErrf("setup --choose supports AirPlay only; use --backend native --room <name> without --choose and configure Shortcut mappings")
	}
	if opts.strict && opts.choose {
		return setupOptions{}, usageErrf("setup --strict cannot be combined with --choose. " + setupScriptHint)
	}
	if opts.strict && opts.backend == "native" {
		return setupOptions{}, usageErrf("setup --strict supports AirPlay only. Omit --strict for native setup.")
	}
	if opts.strict && len(opts.rooms) == 0 && opts.playlistID == "" {
		return setupOptions{}, usageErrf("setup --strict requires --room or --playlist-id. To inspect saved defaults, use homepodctl setup --json.")
	}
	if opts.backend != "" && opts.backend != "airplay" && opts.backend != "native" {
		return setupOptions{}, usageErrf("unknown backend: %q", opts.backend)
	}
	var issues []string
	for i, room := range opts.rooms {
		if !utf8.ValidString(room) {
			return setupOptions{}, usageErrf("setup --room %d must be valid UTF-8", i+1)
		}
		if strings.TrimSpace(room) == "" {
			issues = append(issues, fmt.Sprintf("defaults.rooms[%d] must be non-empty", i))
		}
	}
	if len(issues) > 0 {
		return setupOptions{}, usageErrf("setup produced invalid config: %s", strings.Join(issues, "; "))
	}
	return opts, nil
}

const setupScriptHint = "For scripts, use homepodctl setup --no-input --room <name> --playlist-id <id>. Repeat --room for every room to keep. Add --strict to check them before saving."

func cmdSetup(ctx context.Context, args []string) {
	opts, err := parseSetupOptions(args)
	if err != nil {
		die(err)
	}

	if opts.choose && !setupInputIsTerminal() {
		die(usageErrf("setup --choose requires interactive stdin. " + setupScriptHint))
	}
	var path string
	if opts.choose || opts.strict {
		path, err = configPath()
		if err != nil {
			die(&native.ConfigError{Op: "resolve", Err: err})
		}
	} else {
		path, err = initConfig()
		if err != nil {
			die(err)
		}
	}
	cfg, err := loadConfigOptional()
	if err != nil {
		die(err)
	}
	original := *cfg
	working := *cfg
	cfg = &working

	configUpdated := false
	if opts.backend != "" {
		cfg.Defaults.Backend = opts.backend
		configUpdated = true
	}
	if len(opts.rooms) > 0 {
		cfg.Defaults.Rooms = append([]string(nil), opts.rooms...)
		configUpdated = true
	}
	if opts.playlistID != "" {
		cfg.Defaults.PlaylistID = opts.playlistID
		configUpdated = true
	}
	if issues := validateConfigValues(cfg); len(issues) > 0 {
		die(usageErrf("setup produced invalid config: %s", strings.Join(issues, "; ")))
	}
	if opts.choose && cfg.Defaults.Backend == "native" {
		die(usageErrf("setup --choose supports AirPlay only; use --backend airplay to change the default, or omit --choose for native setup"))
	}
	if opts.strict && cfg.Defaults.Backend == "native" {
		die(usageErrf("setup --strict supports AirPlay only. Use --backend airplay to change the default or omit --strict for native setup."))
	}

	var devices []music.AirPlayDevice
	var playlists []music.UserPlaylist
	var devErr, playlistErr error
	if opts.choose {
		fmt.Fprintln(os.Stderr, "Discovering destinations and playlists; playback will stay unchanged. Enter q at a prompt to cancel.")
		devices, devErr = discoverSetupDevices(ctx)
		playlists, playlistErr = discoverSetupPlaylists(ctx)
		if devErr == nil {
			if playlistErr != nil {
				fmt.Fprintf(os.Stderr, "Playlist discovery failed: %s. You can still choose rooms.\n", formatError(playlistErr))
			}
			selection, err := chooseSetup(os.Stdin, os.Stderr, cfg, devices, playlists, len(opts.rooms) > 0, opts.playlistID != "")
			if err != nil {
				die(err)
			}
			if selection.RoomsChanged {
				cfg.Defaults.Rooms = selection.Rooms
				configUpdated = true
			}
			if selection.Playlist != nil {
				if cfg.Defaults.PlaylistID != selection.Playlist.PersistentID {
					cfg.Defaults.PlaylistID = selection.Playlist.PersistentID
					configUpdated = true
				}
				playlists = []music.UserPlaylist{*selection.Playlist}
			}
			// Create or update configuration only after every prompt completed.
			if configUpdated {
				if cfg.Defaults.Rooms == nil {
					cfg.Defaults.Rooms = []string{}
				}
				if err := native.SaveConfig(cfg); err != nil {
					die(err)
				}
			} else {
				if _, err := initConfig(); err != nil {
					die(err)
				}
				cfg, err = loadConfigOptional()
				if err != nil {
					die(err)
				}
			}
		} else {
			cfg = &original
			configUpdated = false
		}
	} else if configUpdated && !opts.strict {
		if err := native.SaveConfig(cfg); err != nil {
			die(err)
		}
	}

	// Strict setup skips initConfig, including its initial empty room list.
	if opts.strict && cfg.Defaults.Rooms == nil {
		cfg.Defaults.Rooms = []string{}
	}
	// Setup already validated the proposed settings. Strict mode has not saved them yet.
	doctor := collectDoctorReport(ctx, false)
	if !opts.choose {
		devices, devErr = discoverSetupDevices(ctx)
		if cfg.Defaults.Backend != "native" {
			playlists, playlistErr = discoverSetupPlaylists(ctx)
		}
	}
	res := setupResult{
		OK:            doctor.OK && devErr == nil,
		ConfigPath:    path,
		ConfigUpdated: configUpdated,
		Defaults:      cfg.Defaults,
		Doctor:        doctor,
		Devices:       devices,
	}
	res.addGuidance(original.Defaults, playlists, devErr == nil, playlistErr == nil)
	if devErr != nil {
		res.DeviceError = formatError(devErr)
	}
	if playlistErr != nil {
		res.PlaylistError = formatError(playlistErr)
		res.Warnings = append(res.Warnings, "Could not read library playlists: "+res.PlaylistError+". Open Music.app, check Automation permissions, and run homepodctl playlists.")
	}
	if opts.strict {
		// Commit the entire request only after checking the same discovery
		// results that will be shown in the report.
		if err := res.validateStrict(opts); err != nil {
			die(err)
		}
		if err := native.SaveConfig(cfg); err != nil {
			die(err)
		}
	}

	if opts.jsonOut {
		writeJSON(res)
	} else if !quiet {
		if res.Discovery != nil {
			res.printSummary(checkedOutput{os.Stdout}, original.Defaults)
		}
		for _, warning := range res.Warnings {
			fmt.Fprintf(checkedOutput{os.Stdout}, "warning: %s\n", warning)
		}
		fmt.Fprintf(checkedOutput{os.Stdout}, "setup ok=%t config=%s updated=%t\n", res.OK, res.ConfigPath, res.ConfigUpdated)
		fmt.Fprintf(checkedOutput{os.Stdout}, "defaults backend=%s rooms=%s playlist_id=%q\n", cfg.Defaults.Backend, formatRoomList(cfg.Defaults.Rooms), cfg.Defaults.PlaylistID)
		printDoctorReport(doctor, false)
		if devErr != nil {
			fmt.Fprintf(checkedOutput{os.Stdout}, "devices error=%q\n", res.DeviceError)
		} else {
			if err := printDevicesTable(os.Stdout, devices, false); err != nil {
				die(&stdoutError{cause: err, code: exitGeneric})
			}
		}
		if count := len(res.Playlists); count > 0 && res.Discovery != nil && res.Discovery.Playlist.State != "found" {
			label := "playlist suggestions"
			if count == 1 {
				label = "playlist suggestion"
			}
			fmt.Fprintf(checkedOutput{os.Stdout}, "%d %s. Search your library with homepodctl playlists --query <text>.\n", count, label)
		}
		for _, playlist := range res.Playlists {
			fmt.Fprintf(checkedOutput{os.Stdout}, "playlist: %q (%s)\n", playlist.Name, playlist.PersistentID)
		}
		fmt.Fprintln(checkedOutput{os.Stdout}, "next:")
		for _, step := range res.Next {
			fmt.Fprintf(checkedOutput{os.Stdout}, "- %s\n", step)
		}
	}
	if !res.OK {
		exitCode(exitGeneric)
	}
}

func discoverSetupDevices(ctx context.Context) ([]music.AirPlayDevice, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	devices, err := listAirPlayDevices(ctx)
	if err != nil {
		return nil, err
	}
	devices = append([]music.AirPlayDevice(nil), devices...)
	for i := range devices {
		devices[i].NetworkAddress = ""
	}
	return devices, nil
}

func discoverSetupPlaylists(ctx context.Context) ([]music.UserPlaylist, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return listUserPlaylists(ctx, "", 0)
}
