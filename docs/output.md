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
