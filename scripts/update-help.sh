#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${ROOT_DIR}/docs/help"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "${WORK_DIR}"' EXIT
BIN_PATH="${WORK_DIR}/homepodctl-help"
SNAPSHOT_LIST="${ROOT_DIR}/scripts/help-snapshots.txt"

usage() {
  cat <<USAGE
Usage: $(basename "$0") [--out-dir <path>]
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --out-dir)
      [[ -n "${2:-}" ]] || { echo "error: --out-dir requires a path" >&2; usage >&2; exit 2; }
      OUT_DIR="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown arg: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

cd "${ROOT_DIR}"
# Check the entire inventory before touching any existing snapshot.
awk -f "${ROOT_DIR}/scripts/check-help-manifest.awk" "${SNAPSHOT_LIST}" >&2
mkdir -p "${OUT_DIR}"
go build -o "${BIN_PATH}" ./cmd/homepodctl

export HOME="${WORK_DIR}/home" HOMEPODCTL_VERBOSE=0
mkdir -p "${HOME}"

while IFS=$'\t' read -r out_file cmdline || [[ -n "${out_file:-}" ]]; do
  [[ -z "${out_file:-}" || "${out_file}" =~ ^# ]] && continue
  read -r -a cmd_args <<< "${cmdline}"
  "${BIN_PATH}" "${cmd_args[@]}" > "${OUT_DIR}/${out_file}" 2>&1
  if [[ "${cmdline}" == "help config-init" ]]; then
    # Keep interactive help absolute and committed examples portable.
    awk '{
      i = index($0, ENVIRON["HOME"] "/")
      if (i) $0 = substr($0, 1, i - 1) "~" substr($0, i + length(ENVIRON["HOME"]))
      print
    }' "${OUT_DIR}/${out_file}" > "${WORK_DIR}/normalized"
    cat "${WORK_DIR}/normalized" > "${OUT_DIR}/${out_file}"
  fi
done < "${SNAPSHOT_LIST}"

echo "Updated help snapshots in ${OUT_DIR}"
