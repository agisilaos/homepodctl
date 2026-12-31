# Check input files in an editor

Use the editor’s local file associations with a JSON Schema draft 2020-12
validator. YAML routines need an editor that can apply JSON Schema to YAML.
Choose the absolute path to the schema in your checkout.

| File to edit | Local schema |
| --- | --- |
| The config path printed by `homepodctl config validate` | [config.schema.json](config.schema.json) |
| A routine such as `morning.yaml` or `focus.json` | [automation.schema.json](automation.schema.json) |

Associate only the intended files. Leave `$schema` out of the input itself.
The CLI rewrites config files from known fields and can discard extra metadata.
Each schema has an `examples` array with a complete input object. Copy just
the object inside that array to try it in a scratch file. The routine includes
a stop step, so use validation to inspect it without changing playback.

## What the checks cover

- Editors can flag misspelled keys and fields a step ignores. For example, put
  `rooms` under `defaults` for a `play` step. A `volume.set` step can have its own list.
- The schemas favor canonical spelling. Quote version `"1"` in YAML. Write a
  volume Shortcut key as `"50"`. A padded `"050"` can pass CLI validation but
  will not match a lookup for volume 50.
- Write durations without spaces or trailing newlines. The automation schema
  checks the spelling. The CLI checks that the total is between `1s` and
  `10m`, inclusive. Use integer
  literals for volume in JSON. A schema validator may treat `25.0` as an
  integer while the CLI’s JSON decoder rejects it.
- Run the CLI checks after editing. Neither editor validation nor offline
  CLI validation establishes that a room, playlist or Shortcut exists.

```sh
homepodctl config validate --json
homepodctl automation validate -f morning.yaml --json
```

## Check the schemas during development

`go test ./cmd/homepodctl` compares the field lists with the Go types and
checks individual step properties, type markers and references. It runs
the examples and [compatibility cases](../../cmd/homepodctl/testdata/authoring.json)
through the CLI validators. Each case records the expected editor and runtime
verdicts independently. For example, `+1s` parses as a Go duration but the
editor expects `1s`. Conversely, `10m1ns` has valid duration syntax but exceeds
the CLI limit. A valid input file can still fail during execution if a native
playlist name has no matching Shortcut.

To check both input files and [CLI output](../output.md#verify-output-schemas-offline)
on macOS, use a Python environment with `jsonschema` 4.25 and PyYAML 6.
Run from the repository root.

```sh
make check-schemas
```

The first summary covers editor validation, saved configs and generated
presets. The second covers CLI output and counts nested results and error
envelopes separately. A failure stops the target. For input checks alone, run
the following command.

```sh
python3 -B scripts/check-input-schemas.py
```

This optional check validates both schemas, their examples and the editor
verdicts. It compares generated presets with the bundled YAML and exercises
config edits in a temporary home. Each edit reloads the file and checks the
value through the CLI. A rejected edit must preserve the previous file
byte for byte. The regular Go build and tests need no Python schema packages.
