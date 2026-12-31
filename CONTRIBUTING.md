# Contributing

Thanks for contributing!

## Development

- Requirements: macOS + Go toolchain
- Build: `make build`
- Format: `make fmt`
- Test: `make test`
- Vet: `make vet`

## Offline fuzz tests

`make test` runs the seed cases and any saved failures. Run `make fuzz-offline`
on macOS to also generate inputs for the reader, output, settings, plan and
picker tests. These tests use in-memory data without sending playback commands.
Go instruments one target in one package at a time. The default budget is
two seconds per target with two workers, plus build and startup time.

For a longer run with one worker, use
`make fuzz-offline FUZZTIME=30s FUZZPARALLEL=1`. Go keeps interesting inputs
in its build cache and writes minimized failures to the package's
`testdata/fuzz/<target>/<hash>` directory structure. Replay one failure
with the command Go prints, or replace `HASH` in this example with the filename.

```sh
go test ./internal/music -run '^FuzzPlaylistRanking$/^HASH$'
```

## Pull requests

- Keep changes focused and incremental.
- Update `README.md` and `CHANGELOG.md` when user-facing behavior changes.
- Prefer adding tests for logic that can be tested without macOS automation.

## Error Handling Convention

- Treat `main` as the only process-exit boundary.
- Command handlers should signal failure via `die(err)` and explicit early exits via `exitCode(code)`.
- Avoid direct `os.Exit(...)` calls outside `main` so command logic remains easier to test.
