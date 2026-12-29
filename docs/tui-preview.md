# TUI Preview

`homepodctl tui` is a keyboard-driven view of Music.app playback and the AirPlay Rooms that Music.app reports. It is a Preview feature: its keybindings and layout may evolve, while existing non-interactive CLI output contracts remain unchanged.

## Observation boundary

The interface observes one Music.app playback session and its AirPlay device list. It shows the current track, artist, album, playlist, position, duration, shuffle, repeat, and every available or unavailable Room with its selected, active, and volume state.

A selected output belongs to Music.app's playback route; selection alone is not proof that the device is audibly playing. The separate active marker reports Music.app's active flag. Native playback started on a HomePod through Siri, another source device, or a configured Shortcut is not observable through this interface. When `defaults.backend` is `native`, the TUI displays that limitation rather than presenting Music.app state as native state.

## Start and refresh

```sh
homepodctl tui
homepodctl tui --refresh 2s
```

The default refresh interval is two seconds and the minimum is 500 milliseconds. Each refresh and mutation has its own five-second timeout; the TUI session itself stays open until the user quits. Both stdin and stdout must be terminals. Pipes, files and `/dev/null` cannot host the dashboard. Manual refreshes and post-action confirmation remain immediate.

If a refresh fails, the most recent successful snapshot remains visible and is marked stale. Mutating controls stay disabled until a current snapshot arrives. Starting while Music is unavailable opens a disconnected view and keeps retrying.

On the first read, **CONNECTING** means Music has yet to reply. After a
failed first read, **DISCONNECTED** means there is no snapshot to show.
**STALE** means the dashboard still has an older snapshot. Press `r` for
a fresh read if one is not already in progress.

## Keys

| Key | Action |
| --- | --- |
| Space | Play or pause the current Music session |
| `n` / `b` | Next or previous track |
| `s` | Stop playback |
| Up/Down or `j`/`k` | Focus a Room |
| `x` | Stage the focused Room into or out of the pending route |
| Enter | Apply the pending route |
| `+` or `=` / `-` | Raise or lower the focused Room volume by five |
| `r` | Refresh immediately |
| `?` | Toggle help |
| `q` or Ctrl-C | Quit |

Route edits are staged and applied together. The TUI rejects an empty route. Immediately before applying, it checks the route again; after requesting a change, it waits for Music to confirm the new route. If the observed route changes elsewhere while edits are pending, it resets those edits instead of overwriting the newer route.

The count beside **CURRENT ROUTE** reflects the selected outputs. Staging
a Room shows **+ ADD** or **− REMOVE** and leaves that count alone. The
number in **PENDING** counts changes, including any hidden by an ellipsis.
Review each marked Room with the arrow keys before pressing Enter. If you see
**ADD A ROOM**, use `x` on an available Room to keep at least one output.

A volume change is immediate and independent of pending route edits. While
**CONFIRMING** is visible, the dashboard is waiting for Music to report the
requested volume or route. Further changes are blocked. If confirmation
expires, check the current volume or selected Rooms before repeating the
action. Music may have applied the request.

Space only toggles the current Music session. When Music has no resumable track, the TUI directs the user to start one with `homepodctl play` rather than choosing content automatically.

A playing stream with no track name shows **Untitled**. When Music supplies
no duration, the total reads `0:00` and the progress bar stays empty.
The elapsed clock can still advance.

## Presentation and diagnostics

The Midnight + Music palette reserves pink for playback, blue for focus and routing, yellow for pending changes, orange for errors or unavailable Rooms, and green for live connectivity. Text and symbols duplicate every color-coded state. Set `NO_COLOR` to disable color.

Global `--verbose` adds the most recent operation and duration to the status line. On narrow screens the dashboard omits the refresh age and shortens long operation names to keep the duration visible. Global `--quiet` suppresses routine success notices but never hides errors, stale-state warnings, or observation-boundary messages.

The layout condenses as the terminal narrows. Below 48 columns or 14 rows it shows a minimum-size message instead of rendering a misleading or clipped dashboard. The alternate screen is restored when the program exits.

At 48×14 a pending edit or the native playback warning can leave space for
just one Room. Move the focus with the arrow keys or `j` and `k`. A range
such as `2–2/7` means the second of seven Rooms is visible. Press `?` again
to close help.

Long labels end in an ellipsis. Tabs and line breaks appear as spaces, and
terminal control sequences are removed for display. Inspect the `name`
fields in `homepodctl devices --json` for the original Room names. A
shortened label is never sent back to Music as a Room name.

Room setters address Music devices by name. Before volume or route changes, the
dashboard refreshes device identity and rejects missing, unavailable or duplicate
names. Give devices distinct names and refresh before retrying. This preflight
reduces stale-target risk; it is not an atomic lock on changes made in Music.
