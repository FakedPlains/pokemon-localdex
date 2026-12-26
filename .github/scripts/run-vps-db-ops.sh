#!/usr/bin/env bash
set -euo pipefail

# Runner-side helper invoked by `.github/workflows/db-ops.yml`.
# Validates inputs and executes `deploy/db-ops.sh` on the VPS over SSH.
# For `exec-sql` and `exec-file`, streams SQL directly via SSH stdin so arbitrary SQL
# never goes through remote shell interpolation and leaves zero temp .sql files on VPS.
#
# Expected environment variables:
#   ACTION       list | backup | restore | exec-sql | exec-file | restart | redeploy
#   DB_ENV       test | prd
#   NOTE         optional backup note (for backup)
#   KEEP_COUNT   retention count (for backup, default 10)
#   BACKUP_FILE  filename or 'latest' (for restore)
#   PRE_BACKUP   'true' | 'false' (for restore / exec-sql / exec-file / restart / redeploy)
#   PULL_IMAGE   'true' | 'false' (for redeploy, default false)
#   SQL_TARGET   SQL statement (exec-sql) or repo-relative .sql path (exec-file)
#   NO_TX        'true' | 'false' (for exec-sql / exec-file)
#   CONFIRM      'RESTORE' | 'EXEC' | 'RESTART' | 'REDEPLOY' (matching action)
#   SSH_HOST     VPS hostname or IP
#   SSH_USER     VPS SSH username
#   SSH_KEY      VPS SSH private key
#   SSH_PORT     VPS SSH port (default 22)
#   APP_DIR      App directory on VPS (default /opt/pokemon-localdex)

: "${ACTION:?ACTION is required}"
: "${DB_ENV:?DB_ENV is required}"
: "${SSH_HOST:?SSH_HOST is required (configure vars.SERVER_HOST)}"
: "${SSH_USER:?SSH_USER is required (configure vars.SERVER_USER)}"
: "${SSH_KEY:?SSH_KEY is required (configure secrets.SERVER_SSH_KEY)}"

SSH_PORT="${SSH_PORT:-22}"
APP_DIR="${APP_DIR:-/opt/pokemon-localdex}"
NOTE="${NOTE:-}"
KEEP_COUNT="${KEEP_COUNT:-10}"
BACKUP_FILE="${BACKUP_FILE:-latest}"
PRE_BACKUP="${PRE_BACKUP:-true}"
PULL_IMAGE="${PULL_IMAGE:-false}"
SQL_TARGET="${SQL_TARGET:-}"
NO_TX="${NO_TX:-false}"
CONFIRM="${CONFIRM:-}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

case "$DB_ENV" in
  test|prd) ;;
  *)
    echo "[run-vps-db-ops] Error: Invalid db_env '${DB_ENV}' (expected: test|prd)." >&2
    exit 1
    ;;
esac

RESOLVED_SQL_FILE=""
REMOTE_ARGS=()

case "$ACTION" in
  list)
    REMOTE_ARGS=(list --env "$DB_ENV")
    ;;
  backup)
    if ! [[ "$KEEP_COUNT" =~ ^[0-9]+$ ]]; then
      echo "[run-vps-db-ops] Error: keep_count must be a non-negative integer, got '${KEEP_COUNT}'." >&2
      exit 1
    fi
    if [ -n "$NOTE" ] && ! [[ "$NOTE" =~ ^[A-Za-z0-9._-]+$ ]]; then
      echo "[run-vps-db-ops] Error: Invalid note '${NOTE}' (allowed: A-Z, a-z, 0-9, ., _, -)." >&2
      exit 1
    fi
    REMOTE_ARGS=(backup --env "$DB_ENV" --keep "$KEEP_COUNT")
    if [ -n "$NOTE" ]; then
      REMOTE_ARGS+=(--note "$NOTE")
    fi
    ;;
  restore)
    if [ "$CONFIRM" != "RESTORE" ]; then
      echo "[run-vps-db-ops] Error: Confirmation failed. Type 'RESTORE' exactly in confirm input." >&2
      exit 1
    fi
    if ! [[ "$BACKUP_FILE" =~ ^[A-Za-z0-9._-]+$ ]] || [[ "$BACKUP_FILE" == *".."* ]]; then
      echo "[run-vps-db-ops] Error: Invalid backup_file '${BACKUP_FILE}' (must be 'latest' or a plain filename without slashes)." >&2
      exit 1
    fi
    REMOTE_ARGS=(restore --env "$DB_ENV" --file "$BACKUP_FILE" --yes)
    if [ "$PRE_BACKUP" != "true" ]; then
      REMOTE_ARGS+=(--no-pre-backup)
    fi
    ;;
  exec-sql)
    if [ "$CONFIRM" != "EXEC" ]; then
      echo "[run-vps-db-ops] Error: Confirmation failed. Type 'EXEC' exactly in confirm input." >&2
      exit 1
    fi
    if [ -z "${SQL_TARGET//[$' \t\r\n']/}" ]; then
      echo "[run-vps-db-ops] Error: sql_target must contain a non-empty SQL statement when action=exec-sql." >&2
      exit 1
    fi
    REMOTE_ARGS=(exec --env "$DB_ENV" --stdin --yes)
    if [ "$PRE_BACKUP" != "true" ]; then
      REMOTE_ARGS+=(--no-pre-backup)
    fi
    if [ "$NO_TX" = "true" ]; then
      REMOTE_ARGS+=(--no-tx)
    fi
    ;;
  exec-file)
    if [ "$CONFIRM" != "EXEC" ]; then
      echo "[run-vps-db-ops] Error: Confirmation failed. Type 'EXEC' exactly in confirm input." >&2
      exit 1
    fi
    if [ -z "$SQL_TARGET" ]; then
      echo "[run-vps-db-ops] Error: sql_target must be a repo-relative .sql path when action=exec-file." >&2
      exit 1
    fi
    if [[ "$SQL_TARGET" == /* ]] || [[ "$SQL_TARGET" == *".."* ]] || [[ "$SQL_TARGET" != *.sql ]]; then
      echo "[run-vps-db-ops] Error: Invalid sql_target '${SQL_TARGET}' (must be a relative path inside the repo ending with .sql)." >&2
      exit 1
    fi
    candidate="${ROOT_DIR}/${SQL_TARGET}"
    if [ ! -f "$candidate" ]; then
      echo "[run-vps-db-ops] Error: SQL file not found in repository: ${SQL_TARGET}" >&2
      exit 1
    fi
    resolved_dir="$(cd "$(dirname "$candidate")" && pwd -P)"
    root_real="$(cd "$ROOT_DIR" && pwd -P)"
    case "${resolved_dir}/" in
      "${root_real}/"*) ;;
      *)
        echo "[run-vps-db-ops] Error: SQL file resolves outside repository root: ${SQL_TARGET}" >&2
        exit 1
        ;;
    esac
    RESOLVED_SQL_FILE="${resolved_dir}/$(basename "$candidate")"
    echo "[run-vps-db-ops] Streaming repository SQL file: ${SQL_TARGET}"
    REMOTE_ARGS=(exec --env "$DB_ENV" --stdin --yes)
    if [ "$PRE_BACKUP" != "true" ]; then
      REMOTE_ARGS+=(--no-pre-backup)
    fi
    if [ "$NO_TX" = "true" ]; then
      REMOTE_ARGS+=(--no-tx)
    fi
    ;;
  restart)
    if [ "$CONFIRM" != "RESTART" ]; then
      echo "[run-vps-db-ops] Error: Confirmation failed. Type 'RESTART' exactly in confirm input." >&2
      exit 1
    fi
    REMOTE_ARGS=(restart --env "$DB_ENV" --yes)
    if [ "$PRE_BACKUP" != "true" ]; then
      REMOTE_ARGS+=(--no-pre-backup)
    fi
    ;;
  redeploy)
    if [ "$CONFIRM" != "REDEPLOY" ]; then
      echo "[run-vps-db-ops] Error: Confirmation failed. Type 'REDEPLOY' exactly in confirm input." >&2
      exit 1
    fi
    REMOTE_ARGS=(redeploy --env "$DB_ENV" --yes)
    if [ "$PRE_BACKUP" != "true" ]; then
      REMOTE_ARGS+=(--no-pre-backup)
    fi
    if [ "$PULL_IMAGE" = "true" ]; then
      REMOTE_ARGS+=(--pull)
    fi
    ;;
  *)
    echo "[run-vps-db-ops] Error: Unknown action '${ACTION}' (expected: list|backup|restore|exec-sql|exec-file|restart|redeploy)." >&2
    exit 1
    ;;
esac

KEY_FILE="$(mktemp)"
trap 'rm -f "$KEY_FILE"' EXIT
chmod 600 "$KEY_FILE"
printf '%s\n' "$SSH_KEY" > "$KEY_FILE"

# Build POSIX-safe remote command string (single-line, works on bash and dash login shells)
QUOTED_ARGS=""
for arg in "${REMOTE_ARGS[@]}"; do
  QUOTED_ARGS="${QUOTED_ARGS} $(printf '%q' "$arg")"
done
REMOTE_CMD="cd $(printf '%q' "$APP_DIR") && ./deploy/db-ops.sh${QUOTED_ARGS}"

SSH_OPTS=(
  -i "$KEY_FILE"
  -p "$SSH_PORT"
  -o BatchMode=yes
  -o StrictHostKeyChecking=no
  -o UserKnownHostsFile=/dev/null
  -o ConnectTimeout=15
)

case "$ACTION" in
  exec-sql)
    printf '%s\n' "$SQL_TARGET" | ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "$REMOTE_CMD"
    ;;
  exec-file)
    ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "$REMOTE_CMD" < "$RESOLVED_SQL_FILE"
    ;;
  *)
    ssh "${SSH_OPTS[@]}" "${SSH_USER}@${SSH_HOST}" "$REMOTE_CMD" < /dev/null
    ;;
esac
