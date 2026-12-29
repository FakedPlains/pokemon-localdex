#!/usr/bin/env bash
set -euo pipefail

# Sync non-secret deployment scripts & config files from `deploy/` to the VPS
# incrementally (only uploading files whose content hash or executable bit differs).
#
# Safety guarantees:
# - Never syncs or modifies `.env` or `.env.*` (only `.env.example` is allowed).
# - Never deletes existing VPS files (preserves `.env*`, `backups/`, etc.).
# - Syncs only the top-level scripts explicitly requested via `--scripts`
#   (e.g. `deploy.sh`, `db-ops.sh`, `worker-ops.sh`) and only the service config
#   directory requested via `--scope`.
# - Normalizes line endings to LF (eliminating Windows CRLF issues) and sets
#   `chmod 755` on `*.sh`, `chmod 644` on config files.
# - Compares normalized SHA-256 checksums & executable bits against the VPS first;
#   skips upload completely when all files match, and otherwise transfers only the
#   changed/missing files over a reused SSH connection (ControlMaster) into a
#   per-job temporary directory before atomically replacing targets via `mv -f`.
# - Requires zero extra tools on the VPS (standard `sha256sum`, `tar`, `find`,
#   `mkdir`, `chmod`, `mv`, `rm`).
#
# Usage:
#   SSH_HOST=... SSH_USER=... SSH_KEY=... [SSH_PORT=22] [APP_DIR=/opt/pokemon-localdex] \
#     bash .github/scripts/sync-vps-deploy.sh --scope <api|worker|db|caddy|tunnel|all> [--scripts <name.sh,...|all|none>] [--force]

SCOPE="all"
SCRIPTS="all"
FORCE=false

usage() {
  sed -n '4,24p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --scope|-s)
      shift
      [ "$#" -gt 0 ] || { echo "[sync-vps-deploy] Error: --scope requires a value" >&2; exit 1; }
      SCOPE="$1"
      ;;
    --scripts)
      shift
      [ "$#" -gt 0 ] || { echo "[sync-vps-deploy] Error: --scripts requires a value" >&2; exit 1; }
      SCRIPTS="$1"
      ;;
    --force|-f)
      FORCE=true
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[sync-vps-deploy] Error: Unknown argument '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

case "$SCOPE" in
  api|worker|db|caddy|tunnel|all) ;;
  *)
    echo "[sync-vps-deploy] Error: Invalid --scope '${SCOPE}' (expected: api|worker|db|caddy|tunnel|all)" >&2
    exit 1
    ;;
esac

: "${SSH_HOST:?SSH_HOST is required}"
: "${SSH_USER:?SSH_USER is required}"
: "${SSH_KEY:?SSH_KEY is required}"
SSH_PORT="${SSH_PORT:-22}"
APP_DIR="${APP_DIR:-/opt/pokemon-localdex}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DEPLOY_DIR="${ROOT_DIR}/deploy"

if [ ! -d "$DEPLOY_DIR" ]; then
  echo "[sync-vps-deploy] Error: deploy directory not found at ${DEPLOY_DIR}" >&2
  exit 1
fi

TMP_BASE="$(mktemp -d)"
KEY_FILE="${TMP_BASE}/ssh-key"
STAGE_DIR="${TMP_BASE}/stage"
UPLOAD_DIR="${TMP_BASE}/upload"
MANIFEST_FILE="${TMP_BASE}/manifest.txt"
DIFF_OUTPUT_FILE="${TMP_BASE}/diff-output.txt"
CONTROL_SOCK="${TMP_BASE}/ssh-ctl"

mkdir -p "$STAGE_DIR" "$UPLOAD_DIR"

cleanup() {
  # Explicitly tear down the ControlMaster mux process before deleting TMP_BASE
  # so CI steps never hang waiting on an open ControlPersist socket.
  if [ -S "${CONTROL_SOCK}" ]; then
    ssh -O exit -o "ControlPath=${CONTROL_SOCK}" "${SSH_USER}@${SSH_HOST}" >/dev/null 2>&1 || true
  fi
  chmod -R u+rwx "$TMP_BASE" 2>/dev/null || true
  rm -rf "$TMP_BASE"
}
trap cleanup EXIT

chmod 700 "$TMP_BASE"
(
  umask 077
  printf '%s\n' "$SSH_KEY" > "$KEY_FILE"
)
chmod 600 "$KEY_FILE"

SSH_OPTS=(
  -i "$KEY_FILE"
  -p "$SSH_PORT"
  -o BatchMode=yes
  -o StrictHostKeyChecking=no
  -o UserKnownHostsFile=/dev/null
  -o ConnectTimeout=15
  -o ControlMaster=auto
  -o "ControlPath=${CONTROL_SOCK}"
  -o ControlPersist=30s
)

file_sha256() {
  local target="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$target" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$target" | cut -d' ' -f1
  else
    echo "[sync-vps-deploy] Error: Neither sha256sum nor shasum is available locally." >&2
    exit 1
  fi
}

is_secret_or_excluded() {
  local base="$1"
  # Explicitly allow .env.example, block .env and any other .env.*
  if [ "$base" = ".env.example" ]; then
    return 1
  fi
  case "$base" in
    .env|.env.*|*.bak|*.dump|*.sql.gz|*.key|*.pem|.DS_Store)
      return 0
      ;;
    .*)
      # Block any other dotfiles by default
      return 0
      ;;
  esac
  return 1
}

STAGED_FILES=()

stage_file() {
  local src="$1"
  local rel="$2"
  local base
  base="$(basename "$src")"
  if is_secret_or_excluded "$base"; then
    return 0
  fi
  # Deduplicate in case a caller repeats the same script name in --scripts.
  if [ -e "${STAGE_DIR}/${rel}" ]; then
    return 0
  fi
  mkdir -p "${STAGE_DIR}/$(dirname "$rel")"
  tr -d '\r' < "$src" > "${STAGE_DIR}/${rel}"
  case "$base" in
    *.sh) chmod 755 "${STAGE_DIR}/${rel}" ;;
    *)    chmod 644 "${STAGE_DIR}/${rel}" ;;
  esac
  STAGED_FILES+=("$rel")
}

# 1. Stage only the requested top-level deploy/*.sh script(s)
if [ "$SCRIPTS" = "all" ]; then
  for src in "${DEPLOY_DIR}"/*.sh; do
    [ -f "$src" ] || continue
    stage_file "$src" "$(basename "$src")"
  done
elif [ "$SCRIPTS" != "none" ] && [ -n "$SCRIPTS" ]; then
  IFS=',' read -r -a REQUESTED_SCRIPTS <<< "$SCRIPTS"
  for item in "${REQUESTED_SCRIPTS[@]}"; do
    # Trim leading/trailing spaces
    item="${item#"${item%%[![:space:]]*}"}"
    item="${item%"${item##*[![:space:]]}"}"
    [ -n "$item" ] || continue
    if ! [[ "$item" =~ ^[A-Za-z0-9._-]+\.sh$ ]] || [[ "$item" == *".."* ]]; then
      echo "[sync-vps-deploy] Error: Invalid script name '${item}' in --scripts." >&2
      exit 1
    fi
    src="${DEPLOY_DIR}/${item}"
    if [ ! -f "$src" ]; then
      echo "[sync-vps-deploy] Error: Script not found: deploy/${item}" >&2
      exit 1
    fi
    stage_file "$src" "$item"
  done
fi

# 2. Stage non-secret config files for the requested scope(s)
if [ "$SCOPE" = "all" ]; then
  SUBDIRS=(api worker db caddy tunnel)
else
  SUBDIRS=("$SCOPE")
fi

for sub in "${SUBDIRS[@]}"; do
  sub_path="${DEPLOY_DIR}/${sub}"
  [ -d "$sub_path" ] || continue
  while IFS= read -r -d '' src; do
    rel="${src#"${DEPLOY_DIR}/"}"
    stage_file "$src" "$rel"
  done < <(find "$sub_path" -type f -print0)
done

if [ "${#STAGED_FILES[@]}" -eq 0 ]; then
  echo "[sync-vps-deploy] Error: No deploy files matched for scope='${SCOPE}' scripts='${SCRIPTS}'." >&2
  exit 1
fi

CHANGED_FILES=()

if [ "$FORCE" = true ]; then
  CHANGED_FILES=("${STAGED_FILES[@]}")
else
  # Build `<sha256> <x|-> <rel_path>` manifest from LF-normalized staged files
  # and compare against VPS disk state before uploading anything.
  : > "$MANIFEST_FILE"
  for rel in "${STAGED_FILES[@]}"; do
    hash="$(file_sha256 "${STAGE_DIR}/${rel}")"
    need_exec="-"
    case "$rel" in
      *.sh) need_exec="x" ;;
    esac
    printf '%s %s %s\n' "$hash" "$need_exec" "$rel" >> "$MANIFEST_FILE"
  done

  # Single-line POSIX-safe remote diff check (no ANSI-C $'...' quoting).
  # Outputs `CHANGED:<rel>` for files that are missing, symlinked, have a
  # mismatched SHA-256, or lack +x on *.sh. Falls back to marking all files
  # changed if neither sha256sum nor shasum exists on the VPS.
  REMOTE_DIFF_SCRIPT='set -euo pipefail; app_dir="$1"; hash_cmd=""; if command -v sha256sum >/dev/null 2>&1; then hash_cmd="sha256sum"; elif command -v shasum >/dev/null 2>&1; then hash_cmd="shasum -a 256"; fi; while IFS=" " read -r expected_hash need_exec rel; do [ -n "${rel}" ] || continue; target="${app_dir}/deploy/${rel}"; if [ -z "${hash_cmd}" ] || [ ! -f "${target}" ] || [ -L "${target}" ]; then printf "CHANGED:%s\n" "${rel}"; continue; fi; if [ "${need_exec}" = "x" ] && [ ! -x "${target}" ]; then printf "CHANGED:%s\n" "${rel}"; continue; fi; actual_hash="$(${hash_cmd} "${target}" | cut -d" " -f1)"; if [ "${actual_hash}" != "${expected_hash}" ]; then printf "CHANGED:%s\n" "${rel}"; fi; done'

  # Write SSH output to a file instead of process substitution so `set -e`
  # reliably fails the script if SSH auth/network/remote execution fails.
  ssh "${SSH_OPTS[@]}" \
    "${SSH_USER}@${SSH_HOST}" \
    "bash -c $(printf '%q' "$REMOTE_DIFF_SCRIPT") _ $(printf '%q' "$APP_DIR")" \
    < "$MANIFEST_FILE" > "$DIFF_OUTPUT_FILE"

  while IFS= read -r line; do
    case "$line" in
      CHANGED:*)
        rel="${line#CHANGED:}"
        # Only accept paths that exist in our local STAGE_DIR (defense-in-depth).
        if [ -f "${STAGE_DIR}/${rel}" ]; then
          CHANGED_FILES+=("$rel")
        fi
        ;;
    esac
  done < "$DIFF_OUTPUT_FILE"
fi

TOTAL_COUNT="${#STAGED_FILES[@]}"
CHANGED_COUNT="${#CHANGED_FILES[@]}"
UNCHANGED_COUNT=$((TOTAL_COUNT - CHANGED_COUNT))

if [ "$CHANGED_COUNT" -eq 0 ]; then
  echo "[sync-vps-deploy] Scope='${SCOPE}' scripts='${SCRIPTS}' -> all ${TOTAL_COUNT} file(s) already up-to-date on VPS, skipping upload."
  exit 0
fi

# Package only the changed/missing files into UPLOAD_DIR
for rel in "${CHANGED_FILES[@]}"; do
  mkdir -p "${UPLOAD_DIR}/$(dirname "$rel")"
  cp -p "${STAGE_DIR}/${rel}" "${UPLOAD_DIR}/${rel}"
done

TMP_SUFFIX="${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-0}-${GITHUB_JOB:-job}-$$"

# Single-line POSIX-safe remote atomic replace (avoids ANSI-C $'...' quoting so both bash and dash login shells work)
REMOTE_SYNC_SCRIPT='set -euo pipefail; app_dir="$1"; tmp_dir="${app_dir}/deploy/.tmp-sync-$2"; cleanup() { rm -rf "${tmp_dir}"; }; trap cleanup EXIT; mkdir -p "${tmp_dir}"; tar -xf - -C "${tmp_dir}"; cd "${tmp_dir}"; find . -type f | while IFS= read -r rel; do rel="${rel#./}"; mkdir -p "${app_dir}/deploy/$(dirname "${rel}")"; case "${rel}" in *.sh) chmod 755 "${rel}" ;; *) chmod 644 "${rel}" ;; esac; mv -f "${rel}" "${app_dir}/deploy/${rel}"; done'

if [ "$FORCE" = true ]; then
  echo "[sync-vps-deploy] Scope='${SCOPE}' scripts='${SCRIPTS}' (--force) -> syncing ${CHANGED_COUNT} file(s) to ${SSH_USER}@${SSH_HOST}:${APP_DIR}/deploy/ (preserving .env*):"
else
  echo "[sync-vps-deploy] Scope='${SCOPE}' scripts='${SCRIPTS}' -> ${CHANGED_COUNT} of ${TOTAL_COUNT} file(s) changed (${UNCHANGED_COUNT} unchanged, skipped); syncing to ${SSH_USER}@${SSH_HOST}:${APP_DIR}/deploy/ (preserving .env*):"
fi
printf '  - deploy/%s\n' "${CHANGED_FILES[@]}"

tar -cf - -C "$UPLOAD_DIR" . | ssh "${SSH_OPTS[@]}" \
  "${SSH_USER}@${SSH_HOST}" \
  "bash -c $(printf '%q' "$REMOTE_SYNC_SCRIPT") _ $(printf '%q' "$APP_DIR") $(printf '%q' "$TMP_SUFFIX")"

echo "[sync-vps-deploy] Synced ${CHANGED_COUNT} file(s) successfully."
