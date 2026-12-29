# Offline performance checks

Run `make bench-offline` from the repository root with the project's Go toolchain.
It selects only the offline benchmarks, skips regular tests and requests 250 ms
per case. Fixture preparation happens outside the measured loops.

| Workload | What one operation covers |
|---|---|
| Arguments | Check for possible help or JSON flags, including scans of 128 room values. The JSON case requests JSON and the flag-free case isolates parsing. |
| Flag values | Exercise full intent checks for a literal config tail, a flag-shaped room, help after a value and a nested plan with JSON output. |
| Playlist search | Decode and validate the same in-memory JSON for 4,096 playlists, rank and return zero, one or all matches. |
| Config | Validate 1,000 aliases and 6,400 mappings across 32 rooms, build inherited alias rows or compile a two-step play and volume routine for one room. |
| Completion | Build the shared vocabulary or render a full Bash, Zsh or Fish script with 500 aliases and 500 playlist names. |

These loops exclude process startup, live library reads, shell startup, network
traffic and playback. A lower allocation count alone cannot predict how long
Music or a HomePod takes to respond.

## Compare two revisions

Keep the Go version, machine, fixture source and CPU setting the same. Build
both revisions before sampling. If the older revision predates the benchmarks,
copy `cmd/homepodctl/offline_bench_test.go` and
`internal/music/offline_bench_test.go` into the corresponding packages in a
temporary copy of that revision. This works with `6777b06`. Check that both
runs list the same cases. A passing command with no benchmark rows gives no
comparison. Alternate which revision goes first across five pairs.

```sh
go test -run '^$' -bench '^BenchmarkOffline' -benchmem -benchtime=250ms -cpu=1 ./cmd/homepodctl ./internal/music
```

Compare the median and range for each case. Read `ns/op` as elapsed time per
operation, `B/op` as allocated bytes and `allocs/op` as allocation count. Neither
allocation measure gives peak or retained memory. Repeat noisy timings on an
idle machine before attributing a difference to a change.

## Check the outputs

Set `BEFORE` and `AFTER` to absolute paths to the two CLI binaries. Use the same
temporary home for both so any paths in the output match. This example includes
an apostrophe in a playlist and a space in a room.

```sh
(
  set -eu
  : "${BEFORE:?set BEFORE}" "${AFTER:?set AFTER}"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  export HOME="$tmp"
  dir="$HOME/Library/Application Support/homepodctl"
  mkdir -p "$dir"
  cat > "$dir/config.json" <<'JSON'
{"aliases":{"study":{"playlist":"Today's mix","rooms":["Living Room"]}}}
JSON
  for shell in bash zsh fish; do
    "$BEFORE" completion "$shell" > "$tmp/old"
    "$AFTER" completion "$shell" > "$tmp/new"
    diff -u "$tmp/old" "$tmp/new"
  done
  "$BEFORE" config validate --json > "$tmp/old"
  "$AFTER" config validate --json > "$tmp/new"
  diff -u "$tmp/old" "$tmp/new"
)
```

A successful run with no diff means both binaries emitted identical output
for this fixture. Run `make test` for the wider parsing and shell checks.
