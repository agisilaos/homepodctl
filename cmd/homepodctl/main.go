package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
	"github.com/agisilaos/homepodctl/internal/playlisthelper"
)

var (
	version              = "dev"
	commit               = "none"
	date                 = "unknown"
	playbackApp          = newPlaybackApplication()
	searchPlaylists      = music.SearchUserPlaylists
	listUserPlaylists    = music.ListUserPlaylists
	listAirPlayDevices   = music.ListAirPlayDevices
	setShuffle           = music.SetShuffleEnabled
	playPlaylistByID     = music.PlayUserPlaylistByPersistentID
	findPlaylistNameByID = music.FindUserPlaylistNameByPersistentID
	runNativeShortcut    = native.RunShortcut
	initConfig           = native.InitConfig
	lookPath             = exec.LookPath
	configPath           = native.ConfigPath
	loadConfigOptional   = native.LoadConfigOptional
	newStatusTicker      = func(d time.Duration) statusTicker { return realStatusTicker{ticker: time.NewTicker(d)} }
	verbose              bool
	quiet                bool
	jsonErrorOut         bool
)

type statusTicker interface {
	Chan() <-chan time.Time
	Stop()
}

type realStatusTicker struct {
	ticker *time.Ticker
}

func (t realStatusTicker) Chan() <-chan time.Time {
	return t.ticker.C
}

func (t realStatusTicker) Stop() {
	t.ticker.Stop()
}

const (
	exitGeneric = 1
	exitUsage   = 2
	exitConfig  = 3
	exitBackend = 4
)

type globalOptions struct {
	help    bool
	version bool
	verbose bool
	quiet   bool
}

var globalFlagNames = map[string]string{
	"-h": "help", "--help": "help", "--version": "version",
	"-v": "verbose", "--verbose": "verbose", "-q": "quiet", "--quiet": "quiet",
}

func parseGlobalOptions(args []string) (globalOptions, string, []string, error) {
	opts := globalOptions{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return opts, "", nil, usageErrf("missing command")
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			return opts, a, args[i+1:], nil
		}
		switch globalFlagNames[a] {
		case "help":
			opts.help = true
		case "version":
			opts.version = true
		case "verbose":
			opts.verbose = true
		case "quiet":
			opts.quiet = true
		default:
			return globalOptions{}, "", nil, usageErrf("unknown global flag: %s (tip: run `homepodctl --help`)", a)
		}
	}
	return opts, "", nil, nil
}

const commandTimeout = 30 * time.Second

func commandContext(parent context.Context, cmd string) (context.Context, context.CancelFunc) {
	switch cmd {
	case "automation", "status", "now":
		// These commands bound execution or individual reads themselves.
		return context.WithCancel(parent)
	default:
		return context.WithTimeout(parent, commandTimeout)
	}
}

func main() {
	if playlisthelper.IsChild() {
		os.Exit(playlisthelper.Serve())
	}
	playlisthelper.Enable()

	jsonErrorOut = wantsJSONErrors(os.Args[1:])
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		switch v := r.(type) {
		case cliFatal:
			emitAndExit(v.err)
		case cliExit:
			os.Exit(v.code)
		default:
			panic(r)
		}
	}()
	if runtime.GOOS != "darwin" {
		die(errors.New("homepodctl only supports macOS (darwin)"))
	}

	opts, cmd, args, err := parseGlobalOptions(os.Args[1:])
	if err != nil {
		if !jsonErrorOut {
			usage()
		}
		die(err)
	}
	verbose = opts.verbose || envTruthy(os.Getenv("HOMEPODCTL_VERBOSE"))
	quiet = opts.quiet
	if cmd != "tui" {
		debugf("command=%q args=%q", cmd, args)
	}

	if opts.version {
		fmt.Fprintf(checkedOutput{os.Stdout}, "homepodctl %s (%s) %s\n", version, commit, date)
		return
	}

	if opts.help || cmd == "" {
		usage()
		if cmd == "" && !opts.help {
			exitCode(exitUsage)
		}
		return
	}

	// Use the execution parser so flag-looking values and literal tails stay data.
	if hasOfflineHelp(cmd) {
		_, _, help, parseErr := parseCommandArgs(cmd, args)
		if parseErr == nil && help {
			cmdHelp([]string{cmd})
			return
		}
	}

	ctx, cancel := commandContext(context.Background(), cmd)
	defer cancel()

	var cfg *native.Config
	loadCfg := func() *native.Config {
		if cfg != nil {
			return cfg
		}
		loadedCfg, cfgErr := loadConfigOptional()
		if cfgErr != nil {
			die(cfgErr)
		}
		cfg = loadedCfg
		if cmd != "tui" {
			debugf("config: default_backend=%q default_rooms=%v aliases=%d", cfg.Defaults.Backend, cfg.Defaults.Rooms, len(cfg.Aliases))
		}
		return cfg
	}

	switch cmd {
	case "help":
		cmdHelp(args)
	case "version":
		parseFlagOnlyArgs("version", args)
		fmt.Fprintf(checkedOutput{os.Stdout}, "homepodctl %s (%s) %s\n", version, commit, date)
	case "automation":
		if len(args) > 0 && (args[0] == "plan" || args[0] == "run") {
			loadCfg()
		}
		cmdAutomation(ctx, cfg, args)
	case "config":
		cmdConfig(args)
	case "completion":
		cmdCompletion(args)
	case "doctor":
		cmdDoctor(ctx, args)
	case "plan":
		cmdPlan(args)
	case "schema":
		cmdSchema(args)
	case "devices":
		cmdDevices(ctx, args)
	case "playlists":
		cmdPlaylists(ctx, args)
	case "status", "now":
		cmdStatus(ctx, args)
	case "tui":
		cmdTUI(context.Background(), args)
	case "out":
		if len(args) > 0 && args[0] == "set" {
			loadCfg()
		}
		cmdOut(ctx, cfg, args)
	case "aliases":
		cmdAliases(loadCfg(), args)
	case "run":
		cmdRun(ctx, loadCfg(), args)
	case "pause":
		cmdTransport(ctx, args, "pause", playbackApp.Pause)
	case "stop":
		cmdTransport(ctx, args, "stop", playbackApp.Stop)
	case "next":
		cmdTransport(ctx, args, "next", playbackApp.Next)
	case "prev":
		cmdTransport(ctx, args, "prev", playbackApp.Previous)
	case "play":
		cmdPlay(ctx, loadCfg(), args)
	case "volume":
		cmdVolume(ctx, loadCfg(), "volume", args)
	case "vol":
		cmdVolume(ctx, loadCfg(), "vol", args)
	case "native-run":
		cmdNativeRun(ctx, args)
	case "config-init":
		parseFlagOnlyArgs("config-init", args)
		cmdConfigInit()
	case "setup":
		// Human selection has no deadline; each setup backend read is bounded.
		cmdSetup(context.Background(), args)
	default:
		if !jsonErrorOut {
			usage()
		}
		die(usageErrf("unknown command: %q (run `homepodctl --help`)", cmd))
	}
}
