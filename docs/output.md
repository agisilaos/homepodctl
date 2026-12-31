# Reading command output

Use `--json` when a script needs exact names, structured lists or a distinction
between a missing value and empty text. For example, a tab inside a playlist
name appears as `"Jazz\tLive"` in the text table. The decoded JSON name still
contains the tab. Ordinary punctuation, spaces and backslashes in a name
stay as they are in the table.

## Plain rows

| Command with `--plain` | Layout | Columns in order |
| --- | --- | --- |
| `playlists` | Tabs, no header | Persistent ID, name |
| `devices`, `out list` | Aligned with spaces, no header | Name, kind, available, selected, volume |
| `aliases` | Aligned with spaces, no header | Alias, backend, rooms, configured target label |
| `doctor` | Tabs, includes a header | Status, check, message, tip |
| `status`, `now` | Tabs | OK, player, track, artist, album, volume, route, Music connection, Automation permission |
| Action with a playback observation | Tabs | Player, track, artist, album, playlist, output names |

For `status`, selected outputs add a second row starting with `outputs`, a tab
and comma-separated `name=volume` pairs. During a watch, each snapshot has
one or two rows. An action can succeed without an observation and print no
row. Dry runs use a separate summary. An empty alias list can print setup
guidance, whereas an empty playlist search produces no plain rows.

Text fields containing a tab, carriage return or newline use quoted Go string
escapes. Aligned tables also quote vertical tabs and form feeds. This preserves
row boundaries. A name can still contain commas, equals signs or spaces, so
splitting text on those characters cannot reliably recover the original names.
For `config get`, room lists use tabs without a flag. Scalar strings are raw.

## Reports and failures

Keep stdout and stderr separate and save the exit status before another command
runs. With `--json`, these commands can produce useful reports even when they fail.

| Command | What to inspect |
| --- | --- |
| `doctor` | Read `checks` on stdout even on exit 1. Warnings alone return 0. |
| `config validate` | Exit 3 with a report on stdout means invalid values. Read or parse failures put the error on stderr. |
| `status` | A failed observation can produce both a snapshot on stdout and an error on stderr. |
| `automation run` | A failed execution reports steps on stdout and exits 1. Inspect errors and skipped steps before retrying. Input errors happen before execution and go to stderr. |

See the [exit codes](../README.md#exit-codes) and [output schemas](../README.md#json-schemas).

## Read a JSON preview

For `homepodctl plan play Focus --json`, validate the object on stdout against
`plan-response`. Its `command` is `play`. Validate the nested `plan` object against
`action-result` and check `dryRun` before using its fields. A preview with
`ok: true` says the request was resolved. It cannot confirm playback.

For `plan automation run`, the inner object follows `automation-result` and
its `mode` is `dry-run`. A malformed input file can prevent the wrapper from
being produced. On failure, validate any JSON on stderr separately against
`error-response` and compare `error.exitCode` with the process status.

## Verify output schemas offline

On macOS, run this optional check from the checkout with Go and a Python
environment containing `jsonschema` 4.25.

```sh
python3 -B scripts/check-output-schemas.py
```

The check builds a temporary CLI, fetches its schemas with `schema --json`
and tests command responses against draft 2020-12. It uses a temporary
home and puts only that directory on the CLI’s PATH. Before each command it
checks that both `osascript` and `shortcuts` resolve to fixture scripts.
It checks each plan target and its nested result, compares direct and wrapped
automation previews, and rejects unexpected backend calls in the preview
fixtures. It also checks skipped steps and separate stderr envelopes. It cannot
verify live Music permissions, Shortcut behavior or audible playback.

For files you write, see the [input schema checks](schemas/README.md#check-the-schemas-during-development).
