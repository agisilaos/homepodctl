#!/usr/bin/env bash
set -euo pipefail

run_fuzz() {
  local package="$1" target available
  shift
  # go test -fuzz can succeed without running anything for a stale name.
  available=$(go test -list '^Fuzz' "$package")
  for target in "$@"; do
    if ! grep -Fxq -- "$target" <<< "$available"; then
      printf 'Missing fuzz target %s in %s\n' "$target" "$package" >&2
      return 1
    fi
  done
  for target in "$@"; do
    printf 'Fuzzing %s in %s\n' "$target" "$package"
    go test -run '^$' -fuzz "^${target}$" -fuzztime="${FUZZTIME:-2s}" \
      -parallel="${FUZZPARALLEL:-2}" "$package"
  done
}

run_fuzz ./internal/inputdiag FuzzEncodingPosition
run_fuzz ./internal/playlisthelper FuzzRequestFrame
run_fuzz ./internal/music FuzzPlayerMetadata FuzzDeviceMetadata \
  FuzzPlaylistRecord FuzzPlaylistRanking FuzzScriptString
run_fuzz ./cmd/homepodctl FuzzPlaylistOutput FuzzAliasTable FuzzPlanOwnership \
  FuzzConfigAlias FuzzConfigMapping FuzzAutomationFormats FuzzSetupPlaylistQuery FuzzSetupPlaylistPage
