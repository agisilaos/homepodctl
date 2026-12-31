# Config persistence consolidation

`native.SaveConfig(*Config) error` is the sole production writer of
`config.json`. `internal/native` owns path resolution, directory creation,
JSON encoding, file permissions, and `ConfigError` wrapping. `InitConfig`,
setup, and `config set` delegate writes to it. Defaults, command-specific
edits, and validation stay with callers; saving does not normalize values.

## Compatibility

- JSON keeps its existing schema, two-space indentation, and no trailing newline.
- New files use `0600`; existing modes are unchanged. Permission hardening
  is a separate change.
- `InitConfig` delegates to `EnsureConfig`, which also reports whether it
  created a file. Existing regular files remain untouched even when the JSON
  is invalid. Symlinks, directories, other nonregular paths and inspection failures
  other than a missing file return a `ConfigError` before writing.
- Before creating directories, the writer checks that all strings and map
  keys are valid UTF-8. An encoding failure preserves the previous file.
  A literal replacement character is valid. New text fields need the same
  check because Go's JSON encoder silently substitutes malformed bytes.
- Nil input returns an encode `ConfigError` before filesystem changes,
  preventing accidental replacement of a config with JSON `null`.
- Setup and `config set` persistence failures use exit code 3 / `CONFIG_ERROR`,
  replacing their former untyped errors.

## Design choices

An error-only result matches the former setup helper. Callers can use
`native.ConfigPath()` to display the path without expanding the writer's
return contract. A repository interface or storage abstraction would add
indirection for a single local file.

The writer syncs and closes a temporary file in the same directory before
renaming it over the destination. This preserves the prior file if staging
fails. Concurrent writers still need external coordination.
