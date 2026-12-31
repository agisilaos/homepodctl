# homepodctl

Find AirPlay speakers and play Apple Music on your HomePods from a Mac.

Requires macOS and the Music app. macOS may ask to let your terminal control Music.

[Install](#install) · [Quick start](#quick-start-airplay) · [Commands](#command-cheat-sheet) · [Troubleshooting](#common-gotchas) · [Docs](#docs)

## Install

### Homebrew

```sh
brew install agisilaos/tap/homepodctl
homepodctl version
```

<details>
<summary>Build from source with Go 1.27.5</summary>

```sh
git clone https://github.com/agisilaos/homepodctl.git
cd homepodctl
make build
./homepodctl --help
```

Run the checkout binary with `./homepodctl` from this directory. The examples below use the installed command.

</details>

## Usage

### Quick start (AirPlay)

Check which speakers Music can see without changing playback.

```sh
homepodctl devices
```

Look for your speaker’s name. That name is a **room** in `homepodctl`. If it’s missing, check the AirPlay list in Music. If access was denied, check System Settings → Privacy & Security → Automation.

Next, list the playlists in your library. Keep the playlist ID handy if two names look alike.

```sh
homepodctl playlists
```

### Save your defaults

Choose one or more rooms and a playlist in an interactive terminal. This saves preferences without changing playback or the current outputs.

```sh
homepodctl setup --choose
```

<details>
<summary>Select rooms, skip a playlist or cancel</summary>

The AirPlay chooser lists actual destinations and lets you select multiple
available rooms by number. Saved default rooms are marked; pressing Enter keeps
them. Unavailable destinations and duplicate device names cannot be selected.
Then you can search your Music library and choose a default playlist, saved by
persistent ID. Playlist selection is optional: skipping preserves an existing
default. Enter skips playlist search; after matches are shown, Enter searches
again and `s` skips selection. `q` or EOF cancels the guided flow before saving.
If you skip the playlist on your first run, supply one each time or rerun
`homepodctl setup --choose` to save one. If you skip rooms, playback can use
Music’s current outputs. Suggested rooms are examples.

</details>

<details>
<summary>Set defaults without prompts and check diagnostics</summary>

In v0.5.0 and later, scripts can use `--strict` to check AirPlay settings before saving.
macOS can still ask for Automation permission.

For prompt-free setup, run:

```sh
homepodctl setup --no-input
```

Plain `setup` also runs without CLI prompts. It discovers devices and playlists,
preserves existing defaults, and prints `play` and `status` when your saved
playlist and rooms are available. Without a saved playlist, it offers up to three
commands using real playlist IDs. With no saved rooms, examples prefer available
HomePods, then other destinations, then the Mac's speakers; this suggestion does
not save a preference.
Fresh configuration uses AirPlay with empty default rooms and no default
playlist, volume, aliases, or Shortcut mappings.

**Protect working defaults.** Check `homepodctl devices --json` for one
available device per name. Run `homepodctl playlists --query 'Deep Focus' --limit 0 --json` with
your playlist name and use the exact match's `persistentID`. If multiple names
match, confirm the ID before saving.

Pass `--strict` to check the room and playlist ID before writing either default.

```sh
homepodctl setup --no-input --strict --room 'YOUR_ROOM_NAME' --playlist-id 'YOUR_PLAYLIST_ID' --json
```

`--strict` checks only the settings you supply. Provide at least one `--room`
or a `--playlist-id`. Each room name must identify a single available device,
and the playlist ID must match a library playlist with a nonblank name.
A mismatch exits `3` (`CONFIG_ERROR`).
If diagnostics, device discovery or a required library lookup fail, setup exits
`1`. Neither failure creates or changes the config file.
With `--json`, these errors go to stderr and stdout is empty.
Use `--strict` with AirPlay and explicit settings. Omit it for `--choose` or native setup.

Omit `--strict` to save preferences while a speaker is offline.
Check names first because a typo can replace a working room even if setup warns you.

```sh
homepodctl setup --no-input --room 'YOUR_ROOM_NAME' --playlist-id 'YOUR_PLAYLIST_ID'
```

Repeat `--room` for **every** room you want to keep. For example, to correct a
room while keeping the saved playlist, substitute your own names here.

```sh
homepodctl setup --no-input --strict --room Kitchen --room 'Living Room' --json
```

Each explicit setting replaces that default and skips its prompt in `--choose`.
Omitting a setting in noninteractive setup preserves it, even if a room is
offline or a playlist is missing. Setup never infers defaults from current outputs.

**Reading setup results**

Setup summarizes saved and unchanged preferences before diagnostics.
In `homepodctl setup --no-input --json`, `ok` describes diagnostics. To check your
saved AirPlay defaults, inspect the additional `discovery` object.

| Field | Meaning |
| --- | --- |
| `discovery.rooms` | One entry per saved room, in order, or `[]` when none are saved. Each has a `name`, a `state` of `available`, `unavailable`, `ambiguous`, `missing` or `unchecked`, and `previouslySaved` indicating whether that exact name was already a default before this run. |
| `discovery.playlist` | `state` is `found`, `unset`, `missing`, `unnamed` or `unchecked`. A match includes its `name`. For `unnamed`, the ID exists but the playlist needs a name in Music. The ID remains in `defaults.playlistId`. |
| `playlists` | The matching saved playlist or up to three suggestions. Use `homepodctl playlists --limit 0` for the whole library. |

`unchecked` means discovery failed. If Music cannot list playlists, the
warning tells you whether setup saved a new ID or kept the previous one.
For a fixed route, verify the expected
rooms are present and all `available`, and that the playlist is `found`.
The `discovery` object is available for AirPlay setup starting in v0.5.0. Native setup omits it.

`--choose` requires interactive terminal input and AirPlay. Combining it with
`--no-input`, `--json`, `--quiet`, redirected input, or the native backend exits
with a usage error before changing configuration. `--no-input` prevents CLI
prompts; macOS may still display its Automation permission dialogs.

Ordinary setup saves configuration before diagnostics. It exits `0` when
`ok=true` and `1` when `ok=false`, including in JSON and quiet modes. Warnings alone
are nonfatal, including playlist discovery failures. Device discovery errors fail
setup on either backend, while an empty device list is successful. Diagnostic
failure retains saved configuration. JSON reports remain on stdout without an
extra error envelope; errors before diagnostics retain their usual exit codes
and stderr output. If playlists are empty or unavailable, setup provides discovery
or recovery commands instead of an invented playback example.

</details>

### Preview playback

After saving both defaults, check the selected rooms and playlist. The preview may read Music’s current outputs. It does not verify availability or start playback.

```sh
homepodctl play --dry-run
```

For a saved playlist, look for `playlist_id` alongside the rooms. Here’s a two-room example.

```text
dry-run action=play backend=airplay rooms=["Kitchen", "Living Room"] playlist_id="FA00000000000004" shuffle=false
```

Text previews from `--dry-run` and `plan` quote each room separately so names
with spaces or commas stay together. An empty room argument appears as `""`.
Previews omit empty `playlist`, `playlist_id` and `shortcut` fields.
Use `--json` in scripts to read the rooms and playlist ID.

### Play and check the result

This starts your saved playlist on the selected speakers. Check the playing track and outputs, then listen in the intended rooms.

```sh
homepodctl play
homepodctl status
```

Starting in v0.5.0, direct AirPlay `play` warns when Music cannot confirm the requested playlist or rooms. Scripts can [check `confirmation` in the JSON result](#checking-airplay-playback) even when the command exits successfully.

If a command times out, check the room and `homepodctl status` before retrying. [Playback may already have changed](#uncertain-playback-outcomes).

<details>
<summary>Choose a different playlist or room and follow playback</summary>

Use the playback command printed by setup, or replace the placeholders below
with a playlist ID and room name from those lists:

```sh
homepodctl play --playlist-id 'YOUR_PLAYLIST_ID' --room 'YOUR_ROOM_NAME'
```

Alternatively, play by a quoted playlist name or fuzzy query from your library:

```sh
homepodctl play --playlist 'YOUR_PLAYLIST_NAME'
```

With AirPlay, a positional query or `--playlist` picks the highest-ranked match.
For example, `mix` matches `Mix`, `Mix Tape`, `Road Mix`, then `Morning in Texas`
(the letters m, i and x occur in order). Use `--choose` to select among matches.

```sh
homepodctl play 'YOUR_SEARCH_TEXT' --choose
```

With multiple matches, `play --choose` requires a terminal on stdin. The menu
goes to stderr. If writing the menu fails, the command stops before reading
a choice. For scripts, pass `--playlist-id` to select a specific playlist.

AirPlay `play` and `playlists --query` both ignore case and trim the query.
`playlists --query` looks for a continuous substring in the original spacing.
AirPlay search also collapses whitespace and ignores emoji presentation
selectors, zero-width joiners and word joiners. It ranks exact names first,
then prefixes, other substrings and finally scattered letters in order.

Earlier substrings win up to a starting offset of 50 UTF-8 bytes. Ties favor
shorter normalized names in Unicode code points, then the original name
lowercased, then Music library order. If a match surprises you, check
`homepodctl playlists --limit 0 --plain` for the title and ID. A dry run skips
the search. Native playback requires an exact match for the configured playlist key,
including case. A key named `Mix` will not match `mix`.

See status (playback + outputs/route + backend connectivity/auth).
Use `homepodctl status --help` for output fields and watch behavior:

```sh
homepodctl status
```

Shortcut for `status`:

```sh
homepodctl now
```

Watch changes:

```sh
homepodctl status --watch 1s
```

With `--json`, read successive JSON objects until the command ends. Each object
can span several lines. For example, with jq installed, run
`homepodctl status --watch 1s --json | jq --unbuffered -c '{player, route, volume}'`.
The volume is the integer average across selected outputs and is absent when
there are none. A failed observation writes a status with `ok=false` to stdout
and an error to stderr, then exits. `status` and `now` allow 30 seconds per read.
With `--watch`, both continue until Ctrl-C or an error.

`devices` and `out list` work without loading config.json. `out set` still reads your defaults.
`devices --json` and `out list --json` return `[]` when no devices are found.
Scripts that previously checked for `null` should check the array length.
Add `--include-network` to include available network addresses.

</details>

<details>
<summary>Search by name and preview playback by ID</summary>

Search playlists by case-insensitive name substring (use `homepodctl playlists --help`
for focused guidance):

```sh
homepodctl playlists --query 'YOUR_SEARCH_TEXT'
```

The default limit is 50 matches; `--limit 0` removes the limit. Human output explains
when no playlists match. `--json` always emits an array, including `[]` for no
matches (previously `null`); `--plain` retains empty output for no matches. Scripts
that explicitly check for JSON `null` should now check for an empty array.

Now Playing, AirPlay discovery, playlist listing, fuzzy search and playlist
lookup by persistent ID read Music.app on every request. They share a private
helper until the CLI process exits. For a 16-digit hexadecimal ID, the helper
asks Music directly for the matching playlist name.
The helper doesn’t cache results. See the [Music reader guide](docs/music-reader.md)
for response handling and fixture tests. Now Playing compares track and playlist
details before and after reading player controls. If the details differ,
it retries once and returns an error if they still differ. If Music needs
to launch or a native property is unsupported, the CLI can use AppleScript
for that read. If macOS denies access, check System Settings → Privacy & Security
→ Automation for the terminal or app running homepodctl.

Playlist discovery preserves names verbatim, including whitespace, tabs, newlines,
and Unicode, through native JSON transport. Malformed or incomplete playlist
metadata fails the command without returning a partial or corrupted list.
This includes invalid UTF-8 in JSON replies. Missing-field errors identify
the field and playlist record number (starting at 1) without printing the
playlist name. Run with `--verbose` for backend details.

For similar names, run `homepodctl playlists --limit 0 --plain` to match each name to its persistent ID. Copy the ID into `homepodctl play --playlist-id YOUR_PLAYLIST_ID --dry-run`. The preview shows the requested ID without checking whether the playlist still exists.

Omit the playlist target to use `defaults.playlistId`. Otherwise, supply exactly
one target: positional query words, `--playlist <name>`, or `--playlist-id <id>`.
Explicit targets override the saved playlist. Combining target forms or supplying
a blank target is a usage error, including during `--dry-run`. If no target or
default is available, `play` explains how to save or supply one.

</details>

<details>
<summary>Volume, shuffle and preview behavior</summary>

For AirPlay playback, `--volume` accepts 0–100 and overrides `defaults.volume`.
With neither, playback leaves volume unchanged. An explicit volume requires
resolved rooms; a configured default is skipped when no rooms can be resolved.
Invalid volume values fail before playback changes any outputs.

AirPlay `play`, alias `run`, and each automation `play` step resolve playlist
queries or verify explicit persistent IDs before changing outputs, volume, or
shuffle. A missing target or failed lookup leaves those settings unchanged for
that command or step. Aliases without a playlist can still apply settings alone.
Later backend failures stop execution and may leave completed changes in place;
playback changes are not rolled back. Automation retains earlier completed steps.
Native playlist names continue to select configured Shortcut mappings.
The saved default playlist applies to direct `play` and `plan play`; aliases and
automation steps retain their own playlist targets.

`play --dry-run` resolves the backend, rooms, options, and target using the same
validation as execution. It may read Music.app's selected outputs to infer rooms,
but does not search playlists, verify persistent IDs, prompt for a selection, or
check native mappings.
A preview therefore does not guarantee that a playlist exists or uniquely matches.
ID targets appear in the JSON `playlistId` field on both backends.

AirPlay `play --dry-run` and `plan play` show effective `volume` and `shuffle`
settings in text and JSON, including volume `0` and shuffle `false`. Volume is
omitted when playback would leave it unchanged (no configured or explicit volume,
or no resolved rooms). Native playback omits both settings because it does not
apply them. These optional fields also appear in successful AirPlay `play --json`
results; existing JSON fields are unchanged.

`volume`/`vol` previews and JSON results include the requested `volume` on both
backends. Native volume previews do not verify that a Shortcut mapping exists.
AirPlay alias `run` previews and JSON results include the alias volume (or
`defaults.volume` when absent) and alias shuffle when explicitly configured.
Aliases leave shuffle unchanged when unset, even if `defaults.shuffle` is set.
Unchanged settings and settings ignored by native playlist aliases or direct
Shortcuts are omitted. These fields also appear under `plan` in `plan run` and
`plan volume` JSON output and in their text previews. Alias previews do not search
playlists or verify persistent IDs.

To change volume, run `homepodctl vol 50` for the default rooms or `homepodctl volume 35 "Living Room"` for a named room. Without defaults or explicit rooms, AirPlay uses the selected outputs in Music. Native volume requires a room.

</details>

### Interactive TUI (Preview)

<details>
<summary>Start the dashboard and use its keyboard shortcuts</summary>

Open a live Music/AirPlay dashboard with playback, route, and focused-room
volume controls:

```sh
homepodctl tui
```

The TUI shows Music.app's current track and every AirPlay Room reported by
Music.app. It does **not** claim to observe independent native HomePod playback
started through Siri, another device, or the Shortcuts-backed `native` backend.
If native is your configured default, the interface calls out that boundary.

Use Space for play/pause, `n`/`b` for next/previous, `s` to stop, arrows or
`j`/`k` to focus a Room, `x` to stage a route change, Enter to apply it, and
`+`/`-` to change the focused Room's volume. Press `?` for help and `q` to
quit. Route changes are staged so multi-room edits apply once; an empty route
is rejected. The pending count includes changes outside the visible rows.
While the dashboard shows `CONFIRMING`, wait for Music to report the
requested volume or route before issuing another command.

The default refresh interval is two seconds. Override it with
`homepodctl tui --refresh 5s`; values below 500 ms are rejected. A failed
refresh retains the last snapshot as visibly stale, disables mutations, and
keeps retrying. The interface uses text and symbols in addition to color and
honors the `NO_COLOR` environment variable. See the [TUI Preview guide](docs/tui-preview.md).

</details>

## Requirements

- macOS with the Music app
- `osascript` (built-in)
- `shortcuts` (built-in, optional for the `native` backend)
- Go toolchain to build (if building from source)

## Permissions

On first use, macOS may prompt you to allow your terminal (or the built binary) to control:

- Music (via Apple Events)
- Shortcuts (if you use the `native` backend)

## Two playback backends

- `--backend airplay`: selects Music.app AirPlay output device(s) and plays a playlist (the Mac is the sender).
- `--backend native`: runs a Shortcuts automation you map in `config.json` (can be set up so HomePod plays natively).

## Mental model (important)

- **“Rooms” = AirPlay device names** as seen by Music.app (HomePods, Apple TVs, speakers, etc).
- `out set` changes **Music.app’s current AirPlay outputs** (it does not edit your config).
- `play` plays a **Music.app user playlist** (by fuzzy search or by ID).
- `config.json` stores **defaults and aliases** (so `play` can use your saved rooms and playlist).

## Config (defaults + aliases)

<details>
<summary>Set default rooms and playlists or create an alias</summary>

Create minimal configuration without running discovery:

```sh
homepodctl config-init
```

This writes `config.json` under your macOS user config dir (typically
`~/Library/Application Support/homepodctl/config.json`). New configuration has an
AirPlay backend, empty default rooms, no default playlist or volume, and empty
alias and native Shortcut mappings. Setup uses the same initial configuration.

`config-init` reports whether it created the file or left an existing regular
file unchanged. A symlink, directory or other nonregular target is an error.
New config files use `0600` permissions. Updates preserve existing permissions. Config persistence
failures from `config-init`, `setup`, and `config set` use exit code `3`
(`CONFIG_ERROR` in JSON error output).

If `doctor` reports a config error, inspect the file at the reported path, fix its
JSON syntax or access permissions, and run `homepodctl config validate` again.
Save `config.json` as UTF-8. Invalid bytes stop config reads and writes so
an unrelated edit cannot silently rename a room or Shortcut. A literal `�`
is valid. For invalid UTF-8, the location marks the first malformed byte.
For JSON syntax and type errors, the reported line and byte column start at 1.
They mark where decoding failed, which may be the end of a value. A character
such as `π` occupies two UTF-8 bytes. Once the file parses, `config validate`
lists invalid settings by field path.
Rerunning `config-init` does not repair an existing file. To start fresh, move the
existing file aside as a backup, run `homepodctl config-init`, then restore your
defaults and aliases from the backup and validate the result.

Defaults are used when flags are omitted. For example, if you set:

- `defaults.backend = "airplay"`
- `defaults.rooms = ["Bedroom"]`
- `defaults.playlistId = "YOUR_PLAYLIST_ID"`

…then you can just run:

```sh
homepodctl play
```

Save an ID from `homepodctl playlists`, or choose one with `setup --choose`.
The saved ID is looked up before playback; if the playlist is
deleted, playback stops before changing outputs, volume, or shuffle. Find another
playlist and update your defaults:

```sh
homepodctl playlists
homepodctl setup --choose
```

Skipping playlist selection preserves the saved ID, so select a replacement to
recover from a deleted playlist. To add aliases, edit the `aliases` object
in `config.json`.
The following is a manual example; replace its rooms and playlist with your own:

```json
"aliases": {
  "bed": {"backend": "airplay", "rooms": ["Bedroom"]},
  "lr": {"backend": "airplay", "rooms": ["Living Room"]},
  "bed-example": {
    "backend": "airplay",
    "rooms": ["Bedroom"],
    "playlist": "Example Playlist",
    "volume": 50
  }
}
```

The `bed` and `lr` aliases only select outputs; `bed-example` also plays the
configured playlist and sets volume. Run `homepodctl config validate` after
editing. List configured aliases:

```sh
homepodctl aliases
```

Compare `homepodctl aliases --json` with `homepodctl run bed-example --dry-run --json`
before playing. A direct Shortcut takes priority. AirPlay prefers `playlistId`
over a search query. It trims surrounding spaces from the ID and rejects
whitespace-only IDs even in previews. Native aliases prefer the exact
playlist name over an ID.
The human table shows the effective target. JSON keeps the original `target`
label and adds `playlistId` when the ID takes priority. A whitespace-only
AirPlay pin sets `invalidPlaylistId` to true. Plain output keeps the label.

After an AirPlay query, `run --json` includes the query and the playlist ID actually
used. Native ID-only aliases include the ID in previews and the resolved name
after lookup. Previews never look up playlists.

Run an alias from your config:

```sh
homepodctl run bed-example
```

</details>

## Native backend (optional)

<details>
<summary>Map commands to Shortcuts</summary>

Setup with `--backend native` gives mapping guidance. Create your Shortcuts first,
then edit `config.json` to map `room -> playlist -> shortcut name`. For example,
replace the empty `native` object contents with your own rooms, exact playlist
names, and existing Shortcut names:

```json
"native": {
  "playlists": {
    "Bedroom": {"Example Playlist": "BR Play Example Playlist"},
    "Living Room": {"Example Playlist": "LR Play Example Playlist"}
  },
  "volumeShortcuts": {
    "Bedroom": {"30": "BR Volume 30"},
    "Living Room": {"30": "LR Volume 30"}
  }
}
```

These are manual examples, not mappings created by setup or `config-init`.
Validate your configuration and run your mapped playlist:

```sh
homepodctl config validate
homepodctl play --backend native --room "Bedroom" --playlist "Example Playlist"
```

Native playback uses playlist text as an exact configured name. With
`--playlist-id` or a saved default playlist ID, execution looks up the name in
Music.app before selecting the configured Shortcut. Native `play` does not apply
volume or shuffle options and does not use `--choose`; those options affect
AirPlay playback only. Supplied option values are still validated on both backends.

Native `volume` and `vol` require at least one room, even for previews. Pass a room name or set `defaults.rooms`. Blank room names are invalid.

Before a multi-room native playlist or volume action runs, `homepodctl` resolves the Shortcut mapping for every requested room. A missing mapping prevents all Shortcut executions. This is not transactional: if a Shortcut fails at runtime, earlier Shortcuts may already have succeeded.

</details>

## Help

<details>
<summary>Command help, output modes and shell completion</summary>

CLI help:

```sh
homepodctl --help
homepodctl --version
homepodctl --verbose status
homepodctl --quiet out set --room "Bedroom" --dry-run
homepodctl help play
```

Verbose diagnostics can also be enabled via `HOMEPODCTL_VERBOSE=1`.

Run built-in diagnostics:

```sh
homepodctl doctor
homepodctl doctor --json
```

If a readable configuration has invalid settings, `doctor` reports a warning
with the number of issues. Run `homepodctl config validate` for field names.
If several settings are invalid, back up `config.json`, correct them together
in the file and validate again. Each `config set` checks the entire result.
Warnings alone keep the doctor exit code at 0. Unreadable or malformed files
fail the check and give exit code 1. Neither command changes your settings.

Bash, Zsh, and Fish completions share command-specific flags, supported subcommands and `plan` targets, and known values such as rooms, playlists, presets, schema names, and backends. Canonical long options and explicit short aliases are suggested; legacy single-dash names remain accepted without being suggested.

For `config get` and `config set`, type `defaults.` and press Tab to complete the
first path. These five built-in keys need no saved configuration. After a
`config set` path, values stay literal, even if they look like flags.

Configuration values are captured when the script is generated, so regenerate or reinstall completions after updating the CLI or configuration. Pressing Tab does not launch `homepodctl` or call a backend.

Generate shell completions:

```sh
homepodctl completion zsh
homepodctl completion bash
homepodctl completion fish
```

Install shell completions:

```sh
# auto-target default path for shell
homepodctl completion install zsh
homepodctl completion install bash
homepodctl completion install fish
```

To install in a custom directory, end the path with a slash. For example,
`homepodctl completion install zsh --path '~/scripts.d/'` creates
`~/scripts.d/_homepodctl`. A new `~/scripts.d` without the slash is a file.
An existing directory always receives the shell’s default filename. A new
extensionless name is a directory unless it is the default filename itself.
An existing file without a trailing slash is replaced.

Manual load snippets:

```sh
# zsh (~/.zshrc)
fpath=(~/.zsh/completions $fpath)
autoload -Uz compinit && compinit

# bash (~/.bashrc)
source ~/.local/share/bash-completion/completions/homepodctl

# fish
# file is auto-loaded from ~/.config/fish/completions/homepodctl.fish
```

See the [config path reference](docs/config-paths.md) for aliases, native mappings,
reset values and the order of validation errors.

```sh
homepodctl config validate --json
homepodctl config get defaults.backend
homepodctl config get defaults.playlistId
homepodctl config set defaults.backend airplay
homepodctl config set defaults.rooms "Bedroom" "Living Room"
homepodctl config set defaults.playlistId 'YOUR_PLAYLIST_ID'
```

Clear the default playlist with `homepodctl config set defaults.playlistId ""`.
This leaves your other defaults intact.

`config validate` exits `0` for valid configuration and `3` for invalid
configuration in both text and JSON modes. Validation reports stay on stdout;
read or parse errors use stderr. Scripts that previously expected exit `2` for
invalid config values should now expect `3`.

Dry-run mutating commands without side effects:

```sh
homepodctl play --dry-run --json
homepodctl out set --room "Bedroom" --dry-run --json
homepodctl volume 30 --dry-run --json
homepodctl run bed --dry-run --json
```

</details>

## Exit codes

- `0`: success
- `1`: runtime failures, including file read errors, failed setup diagnostics, and all failed automation executions
- `2`: usage/flag/argument validation error
- `3`: config or automation validation error
- `4`: backend command error (`osascript` / `shortcuts`) outside setup diagnostics and automation execution

Automation execution always returns `1` on failure, including backend errors,
missing preconditions, and wait timeouts. With `--json`, the failed run result
is on stdout with step error details; pre-execution errors use stderr instead.
See the [automation exit and output contract](docs/automation-v1-cli-spec.md#exit-codes).

## Plain output

Use `--plain` for compact text where supported. The [row layout reference](docs/output.md)
lists columns and separators. Text cells containing tabs or line breaks use
quoted escapes to keep the row intact. Use `--json` for original field values.

## JSON schemas

List the available schemas with `homepodctl schema --json`. A named result wraps
a JSON Schema (draft 2020-12) in `{name, schema}`. With jq, extract the document
for one status snapshot, including each observation in watch mode.

```sh
homepodctl schema status-result --json | jq '.schema'
```

| Command output | Schema name |
|---|---|
| `status`, `now` | `status-result` |
| `devices`, `out list` | `devices` |
| `playlists`, `aliases` | `playlists`, `aliases` respectively |
| `doctor`, `setup` | `doctor-report`, `setup-result` respectively |
| `config validate`, `config get` | `config-validation`, `config-value` respectively |
| `automation init` | `automation-init` |
| `automation validate`, `automation plan`, `automation run` | `automation-result` |
| Playback actions and their direct previews | `action-result` |
| `plan` wrapper | `plan-response` |
| JSON errors on stderr | `error-response` |

For a wrapped preview, check the inner `plan` against `automation-result` for
`plan automation run` or `action-result` for the other targets. The schemas
describe output. Use `automation validate` to check a routine file.

For input files, [optional editor schemas](docs/schemas/README.md) catch
typos in `config.json` and JSON or YAML routines while you edit. For a wait
step, use a duration such as `20s` without spaces or trailing line breaks.
The CLI validates the total duration separately.

## Command cheat sheet

For `volume` and `vol`, the last `--value` takes precedence over every `--volume`.
Without `--value`, the last `--volume` supplies the level. With neither flag,
the first positional argument supplies it. The chosen level must be 0–100.
A numeric room name cannot replace a negative level.

<details>
<summary>Look up commands by task</summary>

- `homepodctl devices` / `homepodctl out list`: list AirPlay devices
- `homepodctl out set --room <name> ... [--json|--plain|--dry-run]`: select Music.app outputs
- `homepodctl play [<query>] [--json|--plain|--dry-run]` / `homepodctl play --playlist-id <id>`: play the saved default or an explicit playlist
- `homepodctl playlists --query <text> [--json|--plain]`: search playlists
- `homepodctl status [--json|--plain]` / `homepodctl now` / `homepodctl status --watch 1s`: playback, route, and connectivity status
- `homepodctl tui [--refresh 2s]`: interactive Music/AirPlay dashboard and controls (Preview)
- `homepodctl pause|stop|next|prev [--json|--plain]`: transport controls
- `homepodctl volume <0-100> [room ...] [--json|--plain|--dry-run]` / `homepodctl vol ...`: output volume
- `homepodctl aliases [--json|--plain]` / `homepodctl run <alias> [--json|--plain|--dry-run]`: config shortcuts
- `homepodctl native-run --shortcut <name> [--json|--dry-run]`: run a Shortcut directly
- `homepodctl config validate|get|set ...`: validate and edit defaults, aliases and native mappings
- `homepodctl config-init`: create minimal configuration
- `homepodctl setup [--choose|--strict] [--no-input] [--backend ...] [--room ...] [--playlist-id ...]`: discover devices and playlists, save defaults, and suggest next steps
- `homepodctl doctor`: diagnostics checklist
- `homepodctl completion <bash|zsh|fish>`: generate completion script
- `homepodctl plan <command> ...`: preview resolved execution; target `--dry-run`/`--json` flags are canonicalized to safe values, while arguments after a target `--` stay literal
- `homepodctl schema [<name>] [--json]`: inspect JSON output contracts
- `homepodctl automation validate|plan|run|init ...`: routine workflows (non-interactive; `plan` or `run --dry-run` compiles an offline recipe, with live lookups deferred until execution; add `--json` to inspect resolved steps)
- `homepodctl version`: version info

</details>

## Common gotchas

- **Flags belong to commands:** unrelated flags now produce a usage error. For example, `setup --volume 30` is rejected; use `play --volume 30` or `volume 30` instead.
- **Boolean values:** command boolean flags accept `true/false`, `1/0`, `yes/no`, `y/n`, and `on/off`, including separate values such as `--json false`. JSON errors follow the last `--json` value and ignore flag-looking values and arguments after `--`.
- **You built it but it still behaves “old”:** if you run `make build`, the binary is `./homepodctl`. Running `homepodctl ...` might be a different binary on your PATH.
- **Rooms are not flags:** use `--room "Bedroom"` (repeatable), not `--bedroom` / `--Bedroom`.
- **`out set` doesn’t edit config:** it only changes Music.app’s current outputs. Use `setup --choose`, `setup --room "Bedroom"`, or `config set defaults.rooms` to save default rooms.
- **`play` needs a playlist:** run `setup --choose` to save one, or provide an explicit playlist target. Setup suggestions alone do not save a default playlist.

### Checking AirPlay playback

For direct AirPlay `play` without `--dry-run`, exit 0 and JSON `ok=true`
mean Music accepted the request. A successful preview sends no playback
request. Check `confirmation` in `play --json` to see what Music reported.

- `confirmed` means Music reported playing the requested playlist ID. If rooms
  were resolved, including inferred rooms, the selected outputs also matched
  those names with no extras. Order, capitalization and outer spaces are ignored.
  With no resolved rooms, the follow-up reads only the player and playlist.
  In that case `nowPlaying.outputs` is `null` because the route was not checked.
- `unconfirmed` includes a `confirmationReason` when observation failed or the
  state differed. Run `homepodctl status` and check the speakers before retrying.
  Text mode warns on stderr, including with `--quiet` or `--plain`. Plain output
  keeps its existing columns.

The check has up to two seconds within the command deadline. If time permits,
a mismatch or partial response gets one more observation after 200 ms.
Playback commands run only once. Music
reports the player and outputs separately. These observations cannot establish
audibility or continued playback. Native play, previews, aliases and automations
omit confirmation.

If the player read fails with Apple Event timeout `-1712`, status reports
`connection.music` as `unreachable`. A successful player read can still
report `connected` without output details if device discovery fails.
Run `homepodctl devices` to check the route separately. Use `--verbose`
for the underlying error.

### Uncertain playback outcomes

Playback writes and configured Shortcuts run once. A timeout or other failure after
launch may still have changed playback or routing; inspect the target room before
retrying. CLI JSON errors use `OUTCOME_UNCERTAIN` and retain the backend failure exit
code. The dashboard shows the same inspection guidance. Read-only Music discovery
may retry transient errors; cancellation before dispatch starts no write.

### Configuration save failures

Configuration updates are written to a same-directory temporary file, synced and
closed before atomic replacement. Failed staging preserves the prior config and
its permissions. New files use 0600. Symlink and directory config targets are
rejected; use a regular config file. Run one config-writing process at a time.
Atomic replacement does not promise power-loss durability or concurrent-writer
coordination.

### Offline command help

`homepodctl play --help` and `homepodctl help play` show the same focused
guidance before loading configuration. Use `--help` or `-h` on a command or
subcommand, including `out set`, `automation run`, and `config get`, to read
the command's topic without invoking Music or Shortcuts. For the top-level
`plan` command use `homepodctl help plan`. Option values such as
`--playlist --help`, arguments after `--`, and values after the path in
`config set` remain data.

### Output delivery failures

Failed or short stdout writes exit nonzero with a diagnostic on stderr. A
previously successful command becomes a runtime failure (exit 1); configuration
validation retains exit 3 even if its report cannot print. Output can be partial.
Completed configuration changes or playback actions remain applied: inspect state
before retrying. The CLI does not retry writes or actions to recover a receipt,
and status watching stops when stdout fails. TUI terminal rendering uses its own
existing error handling.

## Release

This tool is macOS-only (it relies on `osascript` + Music.app, and optionally `shortcuts`).

- **Continuous verification:** `make verify` accepts development changes and checks the pinned helpers, module metadata, formatting, vet, tests, docs/help, a development-stamped binary and release fixtures without requiring a release version.
- **Prepare release notes:** `make changelog-context VERSION=vX.Y.Z` gathers evidence through `scripts/changelog-context.sh`; prepare and review a concrete top changelog section with linked list items, then commit it.
- **Release preflight:** `make release-check VERSION=vX.Y.Z` runs verification and additionally requires a clean checkout, an unpublished version and its reviewed top changelog section. `make release-check-ci` validates the historical top version and allows its existing tag.
- **Release dry run:** `make release-dry-run VERSION=vX.Y.Z` builds and validates both archives, checksums, approved notes and the Ruby Homebrew formula without publication writes.
- **After approval** run `make release VERSION=vX.Y.Z` to publish a GitHub Release and update the Homebrew formula in `agisilaos/homebrew-tap`.
- **Release toolchain:** Go 1.27.5 for local builds, release commands and all CI jobs.
- **Release scripts:** `scripts/release-check.sh` and `scripts/release.sh`
- **Release guide:** [Preparation, validation and publishing](RELEASING.md). Actual publication requires `main`; the selected tap branch and formula are prepared before tag/GitHub writes.
- **Interrupted release:** the script reports the stopped step and command outcomes. Preserve the original artifacts and follow [manual recovery](docs/release-recovery.md); rerunning does not resume publication.
- **`go install` (after publishing):** `go install github.com/agisilaos/homepodctl/cmd/homepodctl@latest`

## Docs

| Guide | What you’ll find |
|---|---|
| [Documentation index](docs/README.md) | Browse setup and reference guides |
| [Offline performance checks](docs/performance.md) | Compare allocations, timings and generated output with fixture data |
| [Dashboard](docs/tui-preview.md) | Control playback from the terminal |
| [Changelog](CHANGELOG.md) | See release history |

### Automation (v1 design)

Start with the [user quickstart](docs/automation/quickstart-user.md) or [agent quickstart](docs/automation/quickstart-agent.md). See the [CLI specification](docs/automation-v1-cli-spec.md) and [troubleshooting guide](docs/automation/troubleshooting.md).

`automation init` and `automation validate` work even if config.json is malformed. Planning and execution still load your saved defaults.
Use UTF-8 for JSON routines and `automation init --name`. Invalid UTF-8
in JSON input or in text decoded from YAML stops the run before the first
step. See [routine encodings](docs/automation-v1-cli-spec.md#automation-file-format-v1)
for how the CLI chooses a decoder.

Preview a routine from stdin with `homepodctl plan automation run -f - --json < routine.yaml`.
The wrapper checks the child’s dry-run result before returning it under `plan`.
A child failure exits with code 1 (`GENERIC_ERROR` in JSON). The message
includes the child's error code, exit status and explanation when available.
For example, `homepodctl plan native-run` reports a child `USAGE_ERROR`
with exit 2. Run `homepodctl native-run --dry-run` directly to get that exit
status, or use `homepodctl --verbose plan native-run` for raw diagnostics.

Try these previews with explicit rooms to avoid a live route lookup.

```sh
homepodctl plan volume 0 --room "Living Room" --json
homepodctl plan play --playlist "Focus" --room "Living Room" --shuffle=false --json
```

Invalid boolean flags fail before the CLI reads stdin, including on dry runs.
For `play`, set `defaults.rooms` in the routine or config. A `rooms` list on a `play` step fails validation before any step runs.
Room lists in defaults, `out.set` and `volume.set` reject null or blank entries.
Each `out.set` step requires its own nonempty list of rooms. A `volume.set` step
without rooms uses file defaults, then config defaults. If both are empty,
AirPlay infers selected outputs and native volume fails for lack of rooms.
Execution has a 15-minute limit. Each non-wait step has a 30-second timeout.
Wait steps read player state without listing speakers. Each wait timeout covers
polling delays and in-flight Music reads. Cancellation stops both.

Inspect the [preset templates](docs/automation/presets/) before running them.

[Morning](docs/automation/presets/morning.yaml) · [Focus](docs/automation/presets/focus.yaml) · [Winddown](docs/automation/presets/winddown.yaml) · [Party](docs/automation/presets/party.yaml) · [Reset](docs/automation/presets/reset.yaml)

## Disclaimer

This project is not affiliated with Apple.

<img src="assets/logo-lockup.png" width="270" alt="homepodctl logo">
