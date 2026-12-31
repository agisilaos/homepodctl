#!/usr/bin/env bash
set -euo pipefail

run_fuzz() {
  local package="$1" target
  shift
  for target in "$@"; do
    printf 'Fuzzing %s in %s\n' "$target" "$package"
    go test -run '^$' -fuzz "^${target}$" -fuzztime="${FUZZTIME:-2s}" \
      -parallel="${FUZZPARALLEL:-2}" "$package"
  done
}

run_fuzz ./internal/playlisthelper FuzzRequestFrame
run_fuzz ./internal/music FuzzPlayerMetadata FuzzDeviceMetadata \
  FuzzPlaylistRecord FuzzPlaylistRanking FuzzScriptString
run_fuzz ./cmd/homepodctl FuzzPlaylistOutput FuzzAliasTable FuzzPlanOwnership \
  FuzzConfigAlias FuzzConfigMapping FuzzSetupPlaylistQuery FuzzSetupPlaylistPage
