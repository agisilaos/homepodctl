package main

import (
	"fmt"
	"os"

	"github.com/agisilaos/homepodctl/internal/native"
)

func usage() {
	fmt.Fprintf(os.Stderr, `homepodctl - control Apple Music + HomePods (macOS)

Usage:
  homepodctl [--verbose] [--quiet] --help
  homepodctl [--verbose] [--quiet] --version
  homepodctl [--verbose] [--quiet] <command> [args]
  homepodctl --help
  homepodctl --version
  homepodctl help [<command>]
  homepodctl version
  homepodctl config <validate|get|set> [args]
  homepodctl automation <run|validate|plan|init> [args]
  homepodctl plan <run|play|volume|vol|native-run|out set|automation run> [args]
  homepodctl schema [<name>] [--json]
  homepodctl completion <bash|zsh|fish>
  homepodctl completion install <bash|zsh|fish> [--path <file-or-dir>]
  homepodctl setup [--backend airplay|native] [--room <name> ...] [--playlist-id <id>] [--choose | --strict] [--json] [--no-input]
  homepodctl doctor [--json] [--plain]
  homepodctl devices [--json] [--plain] [--include-network]
  homepodctl out list [--json] [--plain] [--include-network]
  homepodctl out set [--room <name> ...] [<room> ...] [--backend airplay] [--json] [--plain] [--dry-run]
  homepodctl playlists [--query <substr>] [--limit N] [--json] [--plain]
  homepodctl status [--json] [--plain] [--watch <duration>]
  homepodctl now [--json] [--plain] [--watch <duration>]
  homepodctl tui [--refresh <duration>]
  homepodctl aliases [--json] [--plain]
  homepodctl run <alias> [--json] [--plain] [--dry-run]
  homepodctl pause [--json] [--plain]
  homepodctl stop [--json] [--plain]
  homepodctl next [--json] [--plain]
  homepodctl prev [--json] [--plain]
  homepodctl play [<playlist-query>] [--backend airplay|native] [--room <name> ...] [--shuffle] [--volume 0-100] [--choose] [--no-input] [--json] [--plain] [--dry-run]
  homepodctl play --playlist <name> | --playlist-id <id> [--backend airplay|native] [--room <name> ...] [--shuffle] [--volume 0-100] [--choose] [--no-input] [--json] [--plain] [--dry-run]
  homepodctl volume <0-100> [<room> ...] [--backend airplay|native] [--json] [--plain] [--dry-run]
  homepodctl vol <0-100> [<room> ...] [--backend airplay|native] [--json] [--plain] [--dry-run]
  homepodctl native-run --shortcut <name> [--json] [--dry-run]
  homepodctl config-init

Notes:
  - backend=airplay uses Music.app AirPlay selection (Mac is the sender).
  - backend=native runs a Shortcut you map in the config file (HomePod plays natively if your Shortcut/Scene is set up that way).
  - defaults come from config.json; use homepodctl setup --choose to discover and save rooms and a playlist.
  - play with no playlist target uses defaults.playlistId; save a default with homepodctl setup --choose.
  - AirPlay play and volume can infer selected outputs when no rooms or defaults are supplied.
  - out set needs explicit or default rooms. Native volume uses configured mappings without AirPlay inference.
  - --verbose (or HOMEPODCTL_VERBOSE=1) prints backend diagnostics to stderr.
  - --quiet suppresses non-essential human-readable success output.
  - exit codes: 0 success, 1 runtime failures, 2 usage/flag errors, 3 config/automation validation errors, 4 backend command failures outside setup diagnostics and automation execution.
  - setup diagnostic failures exit 1 and retain saved configuration, including in JSON and quiet modes.
  - automation execution failures always exit 1, including backend errors, missing preconditions, and timeouts.
`)
}

func cmdHelp(args []string) {
	_, pos, err := parseArgs("help", args)
	if err != nil {
		die(err)
	}
	if len(pos) > 1 {
		die(usageErrf("usage: homepodctl help [<command>]"))
	}
	args = pos
	if len(args) == 0 {
		usage()
		return
	}
	switch args[0] {
	case "playlists":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl playlists - find Music.app user playlists

Usage:
  homepodctl playlists [--query <substring>] [--limit N] [--json] [--plain]

Notes:
  - Reads Music.app user playlists without changing playback; macOS may request Automation permission.
  - --query matches names by case-insensitive substring, not fuzzy search. Omit it to browse without a name filter.
  - --limit defaults to 50 matches; 0 or a negative value removes the limit.
  - --json emits an array of persistentID, name, smart and genius fields; no matches produces [].
  - --plain emits tab-separated ID/name rows without a header; no matches produces no output.
  - Human output reports an empty library or no matching playlists. Empty results exit successfully.
  - Copy a persistentID into play --playlist-id to avoid ambiguous names.
  - A playback preview does not verify that the playlist still exists or change playback.

Examples:
  homepodctl playlists --query chill
  homepodctl playlists --limit 0 --json
  homepodctl play --playlist-id <PERSISTENT_ID> --dry-run --json
`)
	case "devices":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl devices - list Music.app AirPlay outputs

Usage:
  homepodctl devices [--json] [--plain] [--include-network]

Notes:
  - Read-only discovery through Music.app; macOS may request Automation permission.
  - Device names are the room names used by --room. Listing does not select outputs.
  - available, selected and active are Music.app's device properties: availability,
    output selection and activity respectively. Selection alone does not prove playback.
  - --json emits an array with name, kind, available, selected, active, volume and persistentID.
  - --include-network adds networkAddress to JSON when present; it does not expand discovery.
  - --plain removes the table header. The table shows name, kind, available, selected and volume.
  - Use homepodctl status to inspect playback and the current output route.

Examples:
  homepodctl devices
  homepodctl devices --json
  homepodctl devices --json --include-network
`)
	case "status", "now":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl status - inspect Music.app playback and output routing

Usage:
  homepodctl status [--json] [--plain] [--watch <duration>]
  homepodctl now [--json] [--plain] [--watch <duration>]

Notes:
  - now is an alias for status. Reading status does not change playback or outputs.
  - Reports player state, track when present, selected outputs, route and Music/Automation connectivity.
  - --json emits a status object: ok, player, connection and optional track, volume, outputs and route.
  - outputs[].deviceName identifies the device; route contains the selected room names.
  - volume is the integer average of selected output volumes, omitted when no outputs are selected.
  - --plain prints tab-separated ok, player, track name, artist, album, volume, route, music and automation.
    When outputs are selected, a second row starts with outputs and lists device=volume pairs.
  - --watch repeats at a positive duration such as 1s until Ctrl-C or an error. Each read has a 30-second timeout.
  - --watch with --json prints successive JSON objects, not a single JSON array.
  - Use homepodctl devices for available outputs or homepodctl doctor for permission diagnostics.

Examples:
  homepodctl status
  homepodctl now --json
  homepodctl status --watch 1s
`)
	case "play":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl play - play an Apple Music playlist

Usage:
  homepodctl play [<playlist-query>] [--backend airplay|native] [--room <name> ...] [--shuffle] [--volume 0-100] [--choose] [--no-input] [--json] [--plain] [--dry-run]
  homepodctl play --playlist <name> | --playlist-id <id> [--backend airplay|native] [--room <name> ...] [--shuffle] [--volume 0-100] [--choose] [--no-input] [--json] [--plain] [--dry-run]

Notes:
  - With no target, uses defaults.playlistId; save it with setup --choose or setup --playlist-id <id>.
  - An explicit query, --playlist, or --playlist-id overrides the default; supply only one form. Blank targets are usage errors.
  - AirPlay searches Music.app user playlists; native uses an exact configured name (or looks up a name by ID).
  - If --room is omitted, homepodctl uses defaults.rooms from config.json; if that is empty it falls back to Music.app’s currently selected AirPlay outputs (airplay backend).
  - For direct AirPlay play without --dry-run, exit 0 means Music accepted the request.
  - Check JSON confirmation (confirmed or unconfirmed). A successful preview sends no playback request.
  - Confirmation checks playback, playlist ID and any resolved rooms. Check status and listen before retrying.
  - AirPlay --choose prompts only for multiple matches and requires interactive stdin without --no-input; direct IDs bypass selection.
  - --volume must be 0-100. AirPlay requires resolved rooms for explicit volume; a default volume without rooms is skipped.
  - Native play ignores volume, shuffle, and --choose after validating option values.
  - --dry-run shares argument/default validation and room inference, but skips playlist lookup, prompting, and native mapping checks.
  - AirPlay previews show effective shuffle and volume (including false and 0); volume is omitted when unchanged. Native previews omit both.
  - Aliases and automation steps retain their own targets; defaults.playlistId applies to play and plan play only.
  - A missing saved playlist fails before changing outputs, volume, or shuffle; run playlists and setup --choose to select a replacement.
  - Replace the example names and IDs below with values from devices and playlists.

Examples:
  homepodctl play
  homepodctl status
  homepodctl play --dry-run
  homepodctl playlists
  homepodctl play --playlist "YOUR_PLAYLIST_NAME"
  homepodctl play "YOUR_SEARCH_TEXT" --choose
  homepodctl play --room "YOUR_ROOM_NAME" --playlist-id "YOUR_PLAYLIST_ID"
`)
	case "out":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl out - list/set Music.app AirPlay outputs

Usage:
  homepodctl out list [--json] [--plain] [--include-network]
  homepodctl out set [--room <name> ...] [<room> ...] [--backend airplay] [--json] [--plain] [--dry-run]

Notes:
  - Room names must match the AirPlay device names shown by: homepodctl devices
  - out set changes Music.app’s current outputs; it does not modify config.json.
  - Repeat --room to select multiple outputs. These flags override positional rooms.
  - With no explicit rooms, out set uses defaults.rooms and fails if that list is empty.

Examples:
  homepodctl out list
  homepodctl out set --room "Bedroom"
  homepodctl out set --room "Bedroom" --room "Living Room"
`)
	case "volume", "vol":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl volume - set output volume

Usage:
  homepodctl volume <0-100> [<room> ...] [--backend airplay|native] [--json] [--plain] [--dry-run]
  homepodctl vol <0-100> [<room> ...] [--backend airplay|native] [--json] [--plain] [--dry-run]

Notes:
  - The last --value <0-100> wins over any --volume <0-100>. Otherwise the last --volume wins.
  - With either flag, all positional arguments are rooms. Repeat --room <name> to override positional rooms.
  - If no rooms are provided, homepodctl uses defaults.rooms; if empty it uses Music.app’s currently selected outputs (airplay).
  - Native volume requires a nonblank room name from arguments or defaults.rooms, even in previews.
  - Previews and JSON results include the requested volume, including 0. Native previews do not check Shortcut mappings.

Examples:
  homepodctl volume 35
  homepodctl volume 35 "Living Room"
  homepodctl vol --value 0 --room "Living Room" --dry-run
`)
	case "aliases":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl aliases - list configured aliases

Usage:
  homepodctl aliases [--json] [--plain]

Notes:
  - Aliases inherit defaults for omitted backend and empty rooms. A direct Shortcut bypasses playlist selection.
  - The table shows the effective playlist ID when pinned. --plain omits the header and keeps the configured label.
  - In JSON, check playlistId alongside target. AirPlay prefers the ID and native prefers an exact playlist name.
  - Inspect an alias without playing it with homepodctl run <alias> --dry-run --json.
`)
	case "pause", "stop", "next", "prev":
		fmt.Fprintf(checkedOutput{os.Stdout}, `homepodctl %[1]s - control the current Music.app session

Usage:
  homepodctl %[1]s [--json] [--plain]

Notes:
  - This acts immediately on the current session. Room selection and --dry-run are unavailable.
  - A successful action may lack a nowPlaying snapshot. Check homepodctl status before retrying after a timeout.
`, args[0])
	case "run":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl run - execute a configured alias

Usage:
  homepodctl run <alias> [--json] [--plain] [--dry-run]

Notes:
  - Aliases come from config.json (see homepodctl aliases).
  - A direct Shortcut takes priority. AirPlay prefers playlistId over a search and can apply routing and settings alone.
  - Native requires rooms and an exact playlist name or ID. An ID-only alias looks up its name during execution.
  - --dry-run resolves backend/rooms/targets without executing backend calls.
  - AirPlay previews include alias volume (falling back to defaults.volume) and explicitly configured alias shuffle; unset shuffle is unchanged.
  - Native playlist aliases and direct Shortcuts omit volume/shuffle because they do not apply those settings.
`)
	case "native-run":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl native-run - execute a Shortcut by name

Usage:
  homepodctl native-run --shortcut <name> [--json] [--dry-run]

Notes:
  - --dry-run checks the supplied name without looking up or running the Shortcut.
  - If execution fails or times out, check the Shortcut's effects before retrying. Earlier actions may have completed.
`)
	case "doctor":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl doctor - run environment and config diagnostics

Usage:
  homepodctl doctor [--json] [--plain]

Notes:
  - Checks config and command availability and probes Music.app for up to five seconds. Config is unchanged.
  - A missing shortcuts command or unreachable Music backend is a warning. A missing osascript command fails the check.
  - Reports exit 0 for pass or warn and 1 for any fail. Read the report on stdout even on failure.
  - --plain prints tab-separated checks. --json includes checkedAt and an optional tip on each check.
`)
	case "tui":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl tui - interactive Music/AirPlay dashboard (Preview)

Usage:
  homepodctl tui [--refresh <duration>]

Scope:
  - Shows Music.app playback and every AirPlay Room reported by Music.app.
  - Selected outputs are the current Music.app route, not proof of independent native HomePod playback.
  - A native default is called out, but native Shortcut playback is not observed.

Keys:
  space       Play/pause the current Music session
  n / b       Next / previous track
  s           Stop playback
  up/down     Focus a Room (j/k also work)
  x           Stage the focused Room into or out of the pending route
  enter       Apply the pending route
  + / -       Adjust focused Room volume by 5
  r           Refresh immediately
  ?           Toggle help
  q           Quit

Notes:
  - The default refresh interval is 2s; --refresh cannot be below 500ms.
  - Route edits are staged and an empty route is rejected.
  - Failed refreshes retain a clearly marked stale snapshot and disable mutations while retrying.
  - Set NO_COLOR to disable color; every state also has a text or symbol label.
  - Interactive stdin and stdout are required. JSON, plain, and backend flags are not supported.
`)
	case "setup":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl setup - save defaults and check Music without changing playback

Usage:
  homepodctl setup [--backend airplay|native] [--room <name> ...] [--playlist-id <id>] [--choose | --strict] [--json] [--no-input]

In a terminal:
  homepodctl setup --choose
  homepodctl play --dry-run

  Pick rooms and a library playlist to use homepodctl play on its own.
  Enter keeps saved rooms or skips playlist search. At the matches, Enter
  searches again and s skips. Skipping keeps an existing default playlist.
  q or EOF cancels before saving. Setup leaves Music's outputs unchanged.
  --choose requires AirPlay and terminal input. Omit --json, --quiet and --no-input.

For scripts:
  homepodctl devices --json
  homepodctl playlists --query "YOUR_SEARCH_TEXT" --json
  homepodctl setup --no-input --strict --room "YOUR_ROOM_NAME" --playlist-id "YOUR_PLAYLIST_ID" --json

  Use the exact playlist's persistentID. Repeat --room for every room to keep.
  Each supplied setting replaces its default. Omit --playlist-id to keep the saved playlist.
  Without --choose, setup never prompts. macOS can still ask for Automation access.

Before saving:
  --strict checks supplied AirPlay settings. Pass --room or --playlist-id or both.
  Each room must match one available device. The playlist ID must match
  a library playlist with a nonblank name. Rename unnamed playlists in Music.
  A mismatch exits 3. If diagnostics or required discovery fail, setup exits 1.
  Neither failure writes a file. With --json, read errors on stderr.
  Omitted preferences stay as saved, even when offline. Omit --strict with --choose.

Results:
  Plain setup initializes empty AirPlay defaults on first use and checks discovery.
  Suggestions do not set defaults. Without saved rooms, play can use Music's current outputs.
  The preview shows the resolved request. It does not check availability or start playback.
  AirPlay JSON reports discovery.rooms with state and previouslySaved, plus discovery.playlist.
  playlists contains the saved match or up to three suggestions. For the full list,
  use homepodctl playlists --limit 0.
  Without --strict, scripted setup saves before checking, including typos.
  Exit 0 means diagnostics passed. Check warnings and discovery for missing or offline defaults.
  Warnings alone are nonfatal. An empty device list cannot satisfy a strict room check.
  Without --strict, exit 1 after diagnostics leaves saved changes in place.
`)
	case "completion":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl completion - generate shell completion scripts

Usage:
  homepodctl completion <bash|zsh|fish>
  homepodctl completion install <bash|zsh|fish> [--path <file-or-dir>]

Notes:
  - Generation prints the script to stdout. Install creates parent directories and replaces the destination file.
  - Regenerate and reload after updating homepodctl or changing config. Tab completion uses the saved values.
  - --path treats an existing directory, a trailing slash or a new extensionless name as a directory,
    except that the default filename itself can be used as a new file path.

Default files:
  bash  ~/.local/share/bash-completion/completions/homepodctl
  zsh   ~/.zsh/completions/_homepodctl
  fish  ~/.config/fish/completions/homepodctl.fish
`)
	case "config-init":
		path, err := native.ConfigPath()
		if err != nil {
			path = "(config directory unavailable, check HOME)"
		}
		fmt.Fprintf(checkedOutput{os.Stdout}, `homepodctl config-init - create a starter config file

Writes a starter config to:
  %s

Notes:
  - Existing regular files remain unchanged. A symlink, directory or other nonregular target is an error.
  - New config uses AirPlay with empty rooms, no default playlist or volume, and empty aliases/Shortcut mappings.
  - This does not repair invalid config. Repair the file, or move it aside as a backup before creating a new starter config.
  - Run homepodctl setup --choose to save discovered rooms and a playlist, or setup --room <name> --playlist-id <id> --no-input.
`, path)
	case "automation":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl automation - declarative playback routines (v1)

Usage:
  homepodctl automation init --preset <morning|focus|winddown|party|reset> [--name <string>] [--json]
  homepodctl automation validate -f <file|-> [--json]
  homepodctl automation plan -f <file|-> [--json]
  homepodctl automation run -f <file|-> [--dry-run] [--json] [--no-input]

Flags:
  -f, --file <file|->  Read YAML/JSON from a file or stdin (required except for init).
      --dry-run        Preview run without backend calls; no short alias.
      --json           Emit one result object on stdout; pre-execution errors go to stderr.
      --no-input       Explicit non-interactive mode (run never prompts).
      --preset <name>  Select an init preset (required for init).
      --name <string>  Override the generated routine name.

Notes:
  - init and validate work without reading config.json. Validation checks the file without probing live state.
  - plan and run --dry-run compile the same offline recipe using file/config defaults.
  - Use --json to inspect resolved steps; human output shows a summary and step outcomes.
  - Set rooms for play in defaults.rooms. A room list on a play step fails validation.
  - Playlist searches, native playlist-ID lookups, current-output inference, and native mapping checks happen only when the relevant step executes.
  - A successful preview does not guarantee devices, playlists, permissions, or Shortcuts are available.
  - run executes sequentially, stops on the first failed step, and marks later steps skipped.
  - A failed step points to its zero-based steps[index].error in JSON. skipped=true means the step never ran.
  - Inspect saved JSON when available. Check for partial effects before retrying a failed routine.
  - Execution has a 15-minute limit. Each non-wait step has a 30-second timeout.
  - resolved fields remain the offline recipe even after execution-time lookups.
  - init prints YAML; init --json returns preset, name, and YAML content (it does not write a file).

Exit codes:
  0  Success (including validation and previews).
  1  Runtime failure, including file read errors and any failed execution step.
  2  Usage/argument error.
  3  Config or automation file validation error.
  Backend errors, missing preconditions, and wait timeouts during execution exit 1, not 4.
`)
	case "plan":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl plan - preview resolved command execution

Usage:
  homepodctl plan <run|play|volume|vol|native-run|out set|automation run> [args] [--json]

Notes:
  - plan executes the target command in dry-run JSON mode.
  - automation planning supports only automation run in this mode.
  - plan automation run compiles an offline recipe; live lookups and preconditions are deferred until execution.
  - pipe a routine into homepodctl plan automation run -f - --json to preview stdin.
  - child command failures exit 1. Use automation validate directly for validation exit codes.
  - AirPlay play and volume can read Music to infer outputs when rooms are unspecified.
  - the automation result appears under plan in the envelope, with mode=dry-run.
  - use --json for a machine-friendly envelope containing the planned action.
`)
	case "schema":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl schema - inspect machine-readable JSON contracts

Usage:
  homepodctl schema [<name>] [--json]

Notes:
  - Without a name, --json returns a sorted list under schemas.
  - With a name, --json returns name and schema. Extract the schema field for a validator.

Examples:
  homepodctl schema
  homepodctl schema action-result --json | jq '.schema'
`)
	case "config":
		fmt.Fprint(checkedOutput{os.Stdout}, `homepodctl config - inspect and update config values

Usage:
  homepodctl config validate [--json]
  homepodctl config get <path> [--json]
  homepodctl config set <path> <value...>

Supported paths:
  defaults.backend
  defaults.shuffle
  defaults.volume
  defaults.rooms
  defaults.playlistId
  aliases.<name>.backend
  aliases.<name>.rooms
  aliases.<name>.playlist
  aliases.<name>.playlistId
  aliases.<name>.shuffle
  aliases.<name>.volume
  aliases.<name>.shortcut
  native.playlists.<room>.<playlist>
  native.volumeShortcuts.<room>.<0-100>

Notes:
  - get prints rooms separated by tabs. A missing native mapping returns an empty string.
  - get --json returns path and value. The value can be text, a number, a boolean, a room list or null.
  - set treats arguments after the path as data, including --help.
  - defaults.playlistId is a Music.app persistent ID used by play when no target is supplied.
  - Clear it with: homepodctl config set defaults.playlistId ""
`)
	default:
		usage()
	}
}
