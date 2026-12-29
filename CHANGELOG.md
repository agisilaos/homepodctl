# Changelog

All notable changes to this project will be documented in this file.

The format is based on *Keep a Changelog*, and this project adheres to *Semantic Versioning*.

## [v0.5.0] - 2026-12-29

### Added

- Direct AirPlay `play` now checks whether Music reports the requested playlist playing and, when specified or inferred, the expected rooms selected. Exit 0 still means Music accepted the request. Check `confirmation` in JSON or watch for a warning before retrying. [Playback confirmation](https://github.com/agisilaos/homepodctl/commit/4b35cf280708ca8db466bfa8d8088f7c7971ebde) · [Room matching](https://github.com/agisilaos/homepodctl/commit/7647f37d5fcff03f1be3b32b80550e3cf4aea206)
- `setup --strict` checks the AirPlay rooms and playlist ID you supply before saving any changes. [Strict setup](https://github.com/agisilaos/homepodctl/commit/5845b8e1cf082a55e90b7c7673cafb0aafe79a9f)
- Nine new JSON schemas describe command results, including setup and automation. Editor schemas help catch mistakes in configuration and automation files. [Command results](https://github.com/agisilaos/homepodctl/commit/71a836405f6857d434a7ffe3e0dc08495728eedc) · [Editor schemas](https://github.com/agisilaos/homepodctl/commit/dd69f15b781658c924e9b377fdedf24bdfc6fad8)
- Command help works even with a broken config file. Shell completions now suggest schema names and built-in configuration keys. [Offline help](https://github.com/agisilaos/homepodctl/commit/3c690608dea2b1e7267440dcb48a036f6c11f0dd) · [Config completion](https://github.com/agisilaos/homepodctl/commit/07b602dd89959007e04ce4dae96ab2ff5e39c4e4)

### Changed

- **Automation compatibility** — Move room selections from `play` steps to `defaults.rooms`. Routines now reject previously ignored room overrides. Native volume commands also require a target room. [Room validation](https://github.com/agisilaos/homepodctl/commit/dd7b4c7c758fa5edce4e1bc7e4f3448c942998c4)
- Text previews quote each room separately and omit empty playback targets. Use `--json` if your scripts parse previews. [Preview format](https://github.com/agisilaos/homepodctl/commit/0818dd411680b3f6a8103ba86fbcec1fa9075b79)
- Playlist searches use less memory on large libraries, and commands skip building schemas they do not use. [Playlist search](https://github.com/agisilaos/homepodctl/commit/8b928209e7a9e3b10c8a52d330d3729607b9baa4) · [Command startup](https://github.com/agisilaos/homepodctl/commit/0a9f7d3b551d14db083190cbbabad0584ba53089)

### Fixed

- Piped automation plans retain their input, invalid room entries fail before playback, and Music reads respect wait timeouts. [Piped plans](https://github.com/agisilaos/homepodctl/commit/3c0a63556a5eb9c81bb7483f89c0ec2f01d720ca) · [Wait deadlines](https://github.com/agisilaos/homepodctl/commit/0ee3ab9b43457e12888429ed37b655a684de95c1)
- Alias listings and previews now identify the playlist ID that AirPlay playback will use. [Alias listings](https://github.com/agisilaos/homepodctl/commit/1cfdd9749ba4b1e737c64431791368fab4f492fa) · [Preview IDs](https://github.com/agisilaos/homepodctl/commit/1840d374be1a44078b2c869a09d3fec568c6427a)
- Setup reports whether it saved a playlist ID when discovery fails. `doctor` warns about invalid settings and gives more specific recovery steps. [Setup feedback](https://github.com/agisilaos/homepodctl/commit/48e12090e9cf8285884e061644b00c5daf133d9b) · [Diagnostics](https://github.com/agisilaos/homepodctl/commit/4bcf044191a613a4f7d829eeaeda06e962148ab1)
- The dashboard keeps diagnostics visible after resizing and restores feedback for blocked actions after a refresh recovers. [Resizing](https://github.com/agisilaos/homepodctl/commit/3dee3437be375833c1a390e1e08efe9f2df4dfc0) · [Refresh recovery](https://github.com/agisilaos/homepodctl/commit/e54272bfcf67f9451536f762cd6c1d530f6ea067)

## [v0.4.0] - 2026-12-24

### Changed

- Playback, aliases and automations now look up playlists by persistent ID faster. Each request checks Music.app for the current name. [Playlist lookup](https://github.com/agisilaos/homepodctl/commit/d51cfccde9051a5522619e50c133d437df5957e9)
- Now Playing reads fresh details faster during repeated checks. Track and playlist names retain embedded tabs, and the reader retries once if metadata changes during a read. [Now Playing](https://github.com/agisilaos/homepodctl/commit/899b1c1402ab49027868fff1168265ba70727ab5)
- AirPlay discovery now shares the playlist helper and reads Music.app on every request. Device names containing tabs or line breaks retain their routing details, and network addresses stay out of default device listings. [AirPlay discovery](https://github.com/agisilaos/homepodctl/commit/d34d69ed7afd97b837c19870f840973bcc9c45c1)
- Playlist listing and fuzzy search read Music.app on every request and reuse a native helper within the same CLI session. [Playlist search](https://github.com/agisilaos/homepodctl/commit/d740c2111c0d96eb3fbe81b7438a149f4ad8e334) · [Native helper](https://github.com/agisilaos/homepodctl/commit/d04ae3c94dbe01c6016e33dc133a6bdff906fb34)
- Verbose playlist errors identify the native reader or AppleScript fallback. If a fallback read is canceled or times out, the error preserves that reason. [Error handling](https://github.com/agisilaos/homepodctl/commit/d04ae3c94dbe01c6016e33dc133a6bdff906fb34)

## [v0.3.2] - 2026-10-03

### Fixed

- Failed stdout delivery now exits nonzero in command output, including JSON, plain text and buffered tables; completed changes are retained and diagnostics advise inspection before retrying.

- Playback and setup suffix help now matches focused topic help before configuration loading, including `vol` and `-h`. Flag-looking values remain data.

- Playlist discovery preserves names and boolean metadata through JSON transport, rejecting incomplete or malformed records before filtering.

- Configuration saves now replace the file atomically, preserving the previous config on write failure. Symlink and non-file destinations are rejected.
- Playback mutations and Shortcuts now run once. Ambiguous failures return `OUTCOME_UNCERTAIN` with inspection guidance before retrying; read-only queries retain retries.

## [v0.3.1] - 2026-09-29

### Fixed

- `setup` now exits `1` when diagnostics report `ok=false`, including JSON and quiet modes. Reports and saved configuration are retained; warnings alone remain nonfatal.
- AirPlay `play`, aliases, and automation play steps now resolve playlist queries or verify persistent IDs before changing outputs, volume, or shuffle. Failed lookups leave that command or step's settings unchanged; later runtime failures still retain completed changes.
- `doctor` now explains how to repair config errors or preserve the existing file as a backup before creating a fresh config, instead of suggesting that rerunning `config-init` repairs it.
- `volume`/`vol` and AirPlay alias `run` previews now show the volume and shuffle settings they apply, including zero and false. Their JSON results expose the same fields; native playlist and direct Shortcut aliases omit ignored settings.
- `config validate` now exits `3` for invalid config values in both text and JSON modes. Previously JSON mode incorrectly exited `0`, while text mode exited `2`. Validation reports remain on stdout; scripts checking the former exit codes should be updated.
- AirPlay playback previews now expose effective volume and shuffle in text and JSON, including zero and false values. `plan play` and successful `play --json` results include the same optional fields; ignored native settings and unchanged volume are omitted.

## [v0.3.0] - 2026-08-31

### Changed

- Commands now reject unrelated flags instead of silently ignoring them. Scripts that passed options to the wrong command must remove or relocate those options. Boolean parsing is shared across commands, config edits, and environment values. ([#13](https://github.com/agisilaos/homepodctl/pull/13))
- `play` now requires exactly one playlist target: positional query, `--playlist`, or `--playlist-id`. Competing targets and volumes outside 0–100 are rejected on both backends, including during previews. ([#7](https://github.com/agisilaos/homepodctl/pull/7))
- JSON consumers should read native playback ID previews from `playlistId`, not `playlist`, and expect the `plan` command's top-level `args` to show canonical `--dry-run=true` and `--json=true` flags. ([#7](https://github.com/agisilaos/homepodctl/pull/7), [#2](https://github.com/agisilaos/homepodctl/pull/2))
- Bash, Zsh, and Fish completions now share command-specific flags and value suggestions, including `--choose`, supported nested `plan` targets, and short aliases. Regenerate installed completions after upgrading with `homepodctl completion install <bash|zsh|fish>`. ([#14](https://github.com/agisilaos/homepodctl/pull/14))

### Fixed

- `plan` cannot be switched out of dry-run JSON mode by target flags. Previews preserve literal arguments after `--` and flag-looking shortcut or playlist values. JSON errors respect explicit false values, repeated flags, and argument boundaries. ([#2](https://github.com/agisilaos/homepodctl/pull/2), [#13](https://github.com/agisilaos/homepodctl/pull/13))
- Configuration-derived completion values are escaped for each shell so special characters cannot corrupt or execute generated scripts. Malformed config and values a shell cannot represent now produce errors instead of incomplete scripts. ([#3](https://github.com/agisilaos/homepodctl/pull/3))
- Multi-room native playlist and volume actions check all required Shortcut mappings before running any of them, preventing missing mappings from causing partial execution. Runtime Shortcut failures still stop subsequent actions without rolling back earlier ones. ([#5](https://github.com/agisilaos/homepodctl/pull/5))
- Playback previews and execution share request validation, including AirPlay's requirement for rooms when setting an explicit volume. Native execution retains the persistent playlist ID alongside its resolved name. ([#7](https://github.com/agisilaos/homepodctl/pull/7))
- Automation previews and execution share one resolved plan. Run results retain resolved details for successful, failed, and skipped steps and report actual execution timing; live playlist and output lookups remain execution-time operations. Help and documentation now describe the matching JSON and exit-code contracts. ([#6](https://github.com/agisilaos/homepodctl/pull/6), [#12](https://github.com/agisilaos/homepodctl/pull/12))
- Invalid setup options fail before reading or creating config. `setup`, `config set`, and `config-init` share configuration persistence, and write failures consistently return config error code 3. ([#9](https://github.com/agisilaos/homepodctl/pull/9), [#10](https://github.com/agisilaos/homepodctl/pull/10))
- Interrupted release checks restore module files. Publication failures report the stopped step and uncertain command outcomes, retain recovery artifacts, and provide safe manual recovery instructions. Automatic resume remains intentionally unsupported. ([#11](https://github.com/agisilaos/homepodctl/pull/11), [#15](https://github.com/agisilaos/homepodctl/pull/15))

### Development

- Continuous verification no longer depends on a publishable version. CLI subprocess tests isolate configuration and verify stdout and stderr separately; release fixtures cover interrupted checks, partial publication, and ambiguous remote outcomes. ([#4](https://github.com/agisilaos/homepodctl/pull/4), [#8](https://github.com/agisilaos/homepodctl/pull/8), [#15](https://github.com/agisilaos/homepodctl/pull/15))

## [v0.2.0] - 2026-02-23

### Added

- Added `homepodctl setup` for first-run onboarding.

### Changed

- Added global `--quiet` mode to suppress non-essential success output in automation flows.
- Preferred `--room` for `out set` while retaining positional argument compatibility.
- Improved `status --watch` readability with timestamped snapshots.
- Improved CLI/global `--version` behavior for consistent non-interactive usage.
- Expanded integration and command-surface coverage while continuing command handler refactors.
- Standardized release-check/help-snapshot/docs workflow contracts and repository docs structure.

### Fixed

- Fixed `out set` backend defaulting so it resolves to `airplay` when unset.
- Removed non-portable `rg` dependency from release checks.

## [v0.1.4] - 2026-02-14

- feat: improve automation docs, completion UX, and backend resilience (2705777)
- feat(plan): support automation run previews (ed9e981)
- feat(cli): add schema and plan commands for agent-friendly automation (695430e)
- refactor(cli): split playback and doctor/completion handlers from main (ec02ccc)

## [v0.1.3] - 2026-02-13

### Added

- diagnostics: global `--verbose` flag (or `HOMEPODCTL_VERBOSE=1`) to print command/backend resolution details to stderr.
- CLI: `homepodctl plan` for agent-friendly previews that resolve and return dry-run JSON plans for `run`, `play`, `volume/vol`, `native-run`, and `out set`.
- CLI: `homepodctl schema` to list/emit JSON schemas for stable machine output contracts.
- CLI: `homepodctl aliases --json` for machine-readable alias listings.
- CLI: `homepodctl doctor` command with `--json`/`--plain` output for environment/config/backend diagnostics.
- CLI: `homepodctl completion <bash|zsh|fish>` to generate shell completion scripts.
- CLI: `homepodctl config validate|get|set` for config inspection/editing of `defaults.*`.

### Changed

- errors/exit-codes: standardized process exit codes:
  - `2` usage/flag validation issues
  - `3` config read/parse/write failures
  - `4` backend execution failures (`osascript`/`shortcuts`)
  - `1` generic runtime failures
- output: added `--json` support to `run`, `play`, `volume`, `out set`, transport commands, and `native-run`.
- output: added `--plain` support across status/aliases/playlists and action commands for stable script-friendly text mode.
- safety: added `--dry-run` to mutating commands (`run`, `play`, `volume/vol`, `out set`, `native-run`) with structured action previews.
- errors: common AppleScript backend failures now map to concise user-friendly messages in non-verbose mode.
- automation: `homepodctl automation run` now executes steps (not only dry-run), stops on first failure, and marks remaining steps as skipped.
- completion: generated scripts now include config-derived alias/room suggestions for `run` and room-targeted commands.

## [v0.1.2] - 2026-02-12

### Changed

- docs/cli: expanded in-tool help via `homepodctl help <command>` and refreshed README quick-start/mental-model sections.
- airplay UX: when rooms are omitted and `defaults.rooms` is empty, `play`/`volume` now fall back to currently selected Music.app outputs where possible.
- errors: improved unknown-flag and missing-room guidance to point users to `homepodctl help`, `homepodctl devices`, and `config-init`.

### Fixed

- help examples now render quotes correctly (no escaped `\"` sequences in `homepodctl help` output).

## [v0.1.1] - 2025-12-14

- chore(release): normalize tap README install section (aab2e89)
- fix(release): avoid zsh trap nounset error (a552b27)

## [v0.1.0] - 2025-12-14

### Added

- Initial `homepodctl` CLI.
- AirPlay backend via Music.app AppleScript (output selection, playlist playback, volume).
- Native backend via Shortcuts (`shortcuts run`) using config mappings.
- `status` output (track/album/playlist + outputs) and `--watch` polling.
- Config defaults and aliases (`aliases`, `run`), plus interactive playlist selection (`--choose`).
