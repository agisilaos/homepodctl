# Automation Quickstart (User)

Use automation routines to run repeatable playback flows without remembering each command.

## 1) Generate a starter routine

```sh
homepodctl automation init --preset morning > morning.yaml
```

For suggestions while editing, associate the [automation schema](../schemas/README.md)
with `morning.yaml`. Keep the version quoted as `"1"`.

Available presets:

- `morning`
- `focus`
- `winddown`
- `party`
- `reset`

## 2) Edit room names and playlist

In the morning preset, update both `defaults.rooms` and the `out.set` room list.
The first selects rooms for playback and the second changes the route before
playback. Set `defaults.volume` and the later `volume.set` value to the levels you
want. The later step can override the playback volume. Replace `Morning Mix` with
your playlist name or replace `query` with `playlistId` to pin an exact match.

Tip: discover names via:

```sh
homepodctl devices
homepodctl playlists --query chill
```

## 3) Validate and preview

```sh
homepodctl automation validate -f morning.yaml
homepodctl automation plan -f morning.yaml --json
```

Validation checks the file. Planning applies file/config defaults without calling
Music or Shortcuts; `--json` shows the resolved step fields. Playlist and current
output lookups, along with native mapping checks, wait until execution. A preview
can succeed even if a device, playlist, permission, or Shortcut is unavailable.

## 4) Preview the run

```sh
homepodctl automation run -f morning.yaml --dry-run --json
```

This shows the same offline recipe as `automation plan`. Check the rooms,
volume and playlist in each resolved step before continuing.

## 5) Run it

```sh
homepodctl automation run -f morning.yaml --json
```

If a step fails, earlier changes remain in place. Check the failed step's
`error` and inspect playback before retrying.

## Troubleshooting

- Step indices start at zero. For example, `steps[1].timeout` identifies the timeout on the second step.
- Timeout in `wait` step: increase `timeout` or check Music app state.
- Device not found: verify exact room names from `homepodctl devices`.
- See [troubleshooting](troubleshooting.md) for a full symptom/fix matrix.
