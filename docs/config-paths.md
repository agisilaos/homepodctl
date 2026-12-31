# Editing configuration

Use `homepodctl config get PATH --json` to read a saved value. An alias lookup
shows the stored field before defaults apply. Use `homepodctl plan run NAME --json`
to see the effective settings.

For checks as you type, associate the [config schema](schemas/README.md) with your saved file.

## Defaults

| Path | Values accepted by `config set` |
| --- | --- |
| `defaults.backend` | `airplay` or `native` |
| `defaults.rooms` | One or more nonblank room names, one argument per room. Replaces the list. |
| `defaults.playlistId` | A Music persistent ID for direct playback. Pass `""` to clear it. |
| `defaults.shuffle` | `true` or `false` |
| `defaults.volume` | An integer from 0 to 100. Use `null` to clear it. Zero means mute. |

## Aliases

Replace `focus` with your own alias. These commands save settings and preview playback.

```sh
homepodctl config set aliases.focus.backend airplay
homepodctl config set aliases.focus.rooms "Home Office"
homepodctl config set aliases.focus.playlist "Deep Focus"
homepodctl config set aliases.focus.volume 25
homepodctl config set aliases.focus.shuffle false
homepodctl plan run focus --json
```

Omitted backend and rooms use defaults. For AirPlay, setting `aliases.focus.volume`
to `null` restores the default volume if present. Setting `aliases.focus.shuffle`
to `null` leaves Music's shuffle setting alone.

Use `playlistId` to pin an AirPlay playlist by ID. It takes precedence over
`playlist` during AirPlay execution. A nonempty `shortcut` runs that Shortcut
directly and bypasses playlist and volume handling. Clear a text field with `""`.

## Native mappings

Quote the entire path when a room or playlist contains spaces. These commands
map existing Shortcut names. Each volume needs its own mapping. Write the level
as an integer without leading zeros.

```sh
homepodctl config set "native.playlists.Home Office.Deep Focus" "Play Focus"
homepodctl config set "native.volumeShortcuts.Home Office.25" "Office Volume 25"
homepodctl config get "native.volumeShortcuts.Home Office.25" --json
homepodctl config validate --json
```

Dots separate path components. For names containing a dot, edit `config.json`
directly and validate the file. Everything after the path in `config set` is a
value, including flag-like text. For example, `homepodctl config set aliases.focus.playlist --live`
saves a playlist named `--live`.

## Checking a script's result

`config validate --json` writes a report on stdout. Invalid values give
`ok=false` and an `errors` array. The report lists defaults, aliases, playlist
mappings and volume mappings in that order, with map keys sorted within each group.
An unreadable or malformed file produces a `CONFIG_ERROR` envelope on stderr
and no report on stdout. Both failures exit with code 3. A missing file uses
built-in defaults. Validation does not check live rooms, playlists or Shortcuts.

If the error reports invalid UTF-8, open a backup copy of the reported file
in an editor that can show byte offsets. Find the indicated line and count
bytes from 1 within that line. Check the original spelling of the affected
room, alias or Shortcut before saving as UTF-8. Run `config validate` again.
