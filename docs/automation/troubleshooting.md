# Automation Troubleshooting

| Symptom | Likely cause | Check | Fix |
|---|---|---|---|
| `Not authorised to send Apple events` | Terminal/binary missing Automation permission | `homepodctl doctor --plain` | Open System Settings -> Privacy & Security -> Automation, allow terminal app to control Music |
| `Could not connect to Music app` | Music is closed or not responsive | `homepodctl status --json` | Open Music.app, retry, then run `homepodctl doctor` |
| `no playlists match` | Query has no usable match | `homepodctl playlists --limit 0 --json` | Replace the play step's `query` with `playlistId: "YOUR_ID"` using the listed `persistentID`. |
| `no native mapping` | No Shortcut for the room and playlist | `homepodctl config get "native.playlists.Home Office.Deep Focus"` | Substitute your own names in `homepodctl config set "native.playlists.Home Office.Deep Focus" "Play Focus"`. |
| `no native volume mapping` | Missing discrete level | `homepodctl config get "native.volumeShortcuts.Home Office.25"` | Map that exact level with `homepodctl config set "native.volumeShortcuts.Home Office.25" "Office Volume 25"`. |
| `shortcuts run` failed | Missing Shortcut or runtime failure | Check the room and `shortcuts list` | A Shortcut may already have changed playback. Check each affected room before retrying. |
| `no rooms available for volume.set` | AirPlay could not infer selected outputs | `homepodctl status --json` | Supply `rooms` on the step or set `defaults.rooms` in the routine. |
| `native play requires rooms` or `native volume.set requires rooms` | No native destination | Check file defaults and `homepodctl config get defaults.rooms` | Set routine defaults or explicit volume step rooms. Native playback cannot infer AirPlay outputs. |
| Validation error such as `steps[1].timeout` | Invalid field on the second step | `homepodctl automation validate -f routine.yaml --json` | Count from zero and fix the indicated field. Wait durations range from `1s` to `10m`. |
| `plan target did not return valid JSON` | Target command broke its internal JSON contract | `homepodctl plan ... --json` | Retry with the current version; if it persists, report the target command and arguments |

Parse errors identify the file or `stdin` for `-f -`. For JSON, count lines
and UTF-8 bytes within the line from 1. For example, `{"π": !}` fails at
byte column 8. YAML diagnostics use the parser’s own line numbers.

Use this preflight when uncertain:

Planning and dry-run are offline checks; they do not verify live devices,
playlists, permissions, or native mappings. A failed execution exits `1`, including
precondition failures and wait timeouts. With `--json`, inspect the failed step's
`error` on stdout; earlier changes are not rolled back and later steps are skipped.

```sh
homepodctl doctor --json
homepodctl automation validate -f routine.yaml --json
homepodctl automation plan -f routine.yaml --json
homepodctl automation run -f routine.yaml --dry-run --json --no-input
```
