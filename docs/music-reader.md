# Music reader

The CLI reuses one private helper process for Music reads on macOS. Each
request gets fresh data. Playback writes and Shortcuts do not go through this
protocol. The parent owns the request until it has checked the reply.

## Request and reply

Each request occupies one line. The final decimal number identifies that
request. The helper echoes the entire identifier exactly, then a space and a
single line of JSON or a status starting with `!`. JSON strings escape tabs
and line breaks so a title cannot split the reply across lines.

| Example identifier | Request |
|---|---|
| `7` | Read user playlists |
| `D8` | Read AirPlay devices |
| `N9` | Read the player and current media |
| `Q0123456789ABCDEF:10` | Find a playlist name by its 16-digit hexadecimal ID |

An empty library returns an empty list. A playlist lookup with no match
returns `!-1728`. A malformed request, a scanner failure or a failed reply
write ends the helper with a failure. Closing input normally ends it cleanly.

## Recovery

- If the helper is unavailable or Music needs to launch, the parent can use
  AppleScript for that read. A dictionary mismatch such as `!-1700` allows
  fallback for device, player and ID lookup requests. Playlist listing
  reports a read failure for that status.
- Native text properties must contain valid UTF-8. Invalid bytes follow the
  existing conversion failure path (`-1700`) before JSON encoding can change
  a name or ID. A literal replacement character (`�`) is valid text.
- Permission denial and Apple Event timeout `!-1712` are reported as errors.
  A timeout does not establish that permission was denied.
- For Now Playing, the helper reads metadata on both sides of the player
  controls. If the two observations disagree, it tries that sequence once
  more. A second mismatch returns `!changed`.
- The parent discards a helper with a mismatched reply or broken stream and
  can retry a read once. These read retries do not repeat playback commands.

## Offline verification

Run the following from the repository root on macOS.

```sh
go test ./internal/playlisthelper
go test ./internal/music -run '^TestReaderStatusDependsOnOperation$'
```

The first command exercises descriptor, player and stream fixtures. The
second uses a local process that returns known statuses. Neither needs
access to a Music library. These tests cannot establish permission behavior
on a particular Mac, actual Music metadata or audibility on a speaker.
