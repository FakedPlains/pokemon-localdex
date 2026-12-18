#!/usr/bin/env bash
set -euo pipefail

# Sync non-secret deployment scripts & config files from `deploy/` to the VPS.
#
# Safety guarantees:
# - Never syncs or modifies `.env` or `.env.*` (only `.env.example` is allowed).
# - Never deletes existing VPS files (preserves `.env*`, `backups/`, etc.).
# - Syncs only the top-level scripts explicitly requested via `--scripts`
#   (e.g. `deploy.sh`, `db-ops.sh`, `worker-ops.sh`) and only the service config
#   directory requested via `--scope`.
# - Normalizes line endings to LF (eliminating Windows CRLF issues) and sets
#   `chmod 755` on `*.sh`, `chmod 644` on config files.
# - Transfers over a single SSH `tar` stream into a per-job temporary directory
#   and atomically replaces targets via `mv -f` (safe for parallel deploys).
# - Requires zero extra tools on the VPS (standard `tar`, `find`, `mkdir`, `chmod`, `mv`, `rm`).
#
# Usage:
#   SSH_HOST=... SSH_USER=... SSH_KEY=... [SSH_PORT=22] [APP_DIR=/opt/pokemon-localdex] \
#     bash .github/scripts/sync-vps-deploy.sh --scope <api|worker|web|db|all> [--scripts <name.sh,...|all|none>]

SCOPE="all"
SCRIPTS="all"

usage() {
  sed -n '4,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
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
  api|worker|web|db|all) ;;
  *)
    echo "[sync-vps-deploy] Error: Invalid --scope '${SCOPE}' (expected: api|worker|web|db|all)" >&2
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

KEY_FILE="$(mktemp)"
STAGE_DIR="$(mktemp -d)"
trap 'rm -rf "$KEY_FILE" "$STAGE_DIR"' EXIT

chmod 600 "$KEY_FILE"
printf '%s\n' "$SSH_KEY" > "$KEY_FILE"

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
  mkdir -p "${STAGE_DIR}/$(dirname "$rel")"
  tr -d '\r' < "$src" > "${STAGE_DIR}/${rel}"
  case "$base" in
    *.sh) chmod 755 "${STAGE_DIR}/${rel}" ;;
    *)    chmod 644 "${STAGE_DIR}/${rel}" ;;
  esac
  STAGED_FILES+=("$rel")
}

# 1. Sync only the requested top-level deploy/*.sh script(s)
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

# 2. Sync non-secret config files for the requested scope(s)
if [ "$SCOPE" = "all" ]; then
  SUBDIRS=(api worker web db)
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

TMP_SUFFIX="${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-0}-${GITHUB_JOB:-job}-$$"

# Single-line POSIX-safe remote command (avoids ANSI-C $'...' quoting so both bash and dash login shells work)
REMOTE_SCRIPT='set -euo pipefail; app_dir="$1"; tmp_dir="${app_dir}/deploy/.tmp-sync-$2"; cleanup() { rm -rf "${tmp_dir}"; }; trap cleanup EXIT; mkdir -p "${tmp_dir}"; tar -xf - -C "${tmp_dir}"; cd "${tmp_dir}"; find . -type f | while IFS= read -r rel; do rel="${rel#./}"; mkdir -p "${app_dir}/deploy/$(dirname "${rel}")"; case "${rel}" in *.sh) chmod 755 "${rel}" ;; *) chmod 644 "${rel}" ;; esac; mv -f "${rel}" "${app_dir}/deploy/${rel}"; done'

echo "[sync-vps-deploy] Scope='${SCOPE}' scripts='${SCRIPTS}' -> syncing ${#STAGED_FILES[@]} file(s) to ${SSH_USER}@${SSH_HOST}:${APP_DIR}/deploy/ (preserving .env*):"
printf '  - deploy/%s\n' "${STAGED_FILES[@]}"

tar -cf - -C "$STAGE_DIR" . | ssh \
  -i "$KEY_FILE" \
  -p "$SSH_PORT" \
  -o BatchMode=yes \
  -o StrictHostKeyChecking=no \
  -o UserKnownHostsFile=/dev/null \
  -o ConnectTimeout=15 \
  "${SSH_USER}@${SSH_HOST}" \
  "bash -c $(printf '%q' "$REMOTE_SCRIPT") _ $(printf '%q' "$APP_DIR") $(printf '%q' "$TMP_SUFFIX")"

echo "[sync-vps-deploy] Synced ${#STAGED_FILES[@]} file(s) successfully."
