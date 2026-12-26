#!/usr/bin/env bash
set -euo pipefail

# Standalone PostgreSQL backup, list, atomic restore/rollback, SQL execution & lifecycle helper for VPS
# (Can be invoked directly on the VPS over SSH or called by GitHub Actions workflows.)
#
# Usage:
#   ./deploy/db-ops.sh list     --env <test|prd>
#   ./deploy/db-ops.sh backup   --env <test|prd> [--note <label>] [--keep <N>]
#   ./deploy/db-ops.sh restore  --env <test|prd> --file <filename|latest> [--no-pre-backup] [--yes]
#   ./deploy/db-ops.sh exec     --env <test|prd> (--sql <statement> | --file <path> | --stdin) [--no-tx] [--no-pre-backup] [--yes]
#   ./deploy/db-ops.sh restart  --env <test|prd> [--no-pre-backup] [--yes]
#   ./deploy/db-ops.sh redeploy --env <test|prd> [--pull] [--no-pre-backup] [--yes]
#
# Options:
#   --env <name>        Target DB environment (reads deploy/db/.env.<name>, e.g. test, prd)
#   --env-file <path>   Explicit DB env file path (overrides deploy/db/.env.<env>)
#   --backup-dir <dir>  Backup directory (default: <repo>/backups/<env>)
#   --note <label>      Optional suffix for backup filename (A-Z, a-z, 0-9, ., _, -)
#   --keep <N>          Keep newest N backups after backup (default: 10; 0 = keep all)
#   --file <name|path>  Backup filename/'latest' (for restore) or .sql file path (for exec)
#   --sql <statement>   Inline SQL statement to execute (for exec)
#   --stdin             Read SQL payload from standard input (for exec; requires --yes)
#   --no-tx             Execute SQL without wrapping in --single-transaction (for VACUUM / CONCURRENTLY)
#   --pull              Pull latest postgres image before removing the old container (for redeploy)
#   --no-pre-backup     Skip creating a safety pre-operation backup snapshot
#   -y, --yes           Skip interactive confirmation prompt (for CI/automation)
#   -h, --help          Show this help message

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_DIR="$ROOT_DIR/deploy"

CLEANUP_FILES=()
cleanup() {
  if [ "${#CLEANUP_FILES[@]}" -gt 0 ]; then
    rm -f "${CLEANUP_FILES[@]}"
  fi
}
trap cleanup EXIT

usage() {
  sed -n '4,28p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

if [ "$#" -eq 0 ]; then
  usage
  exit 1
fi

CMD="$1"
shift

case "$CMD" in
  -h|--help|help)
    usage
    exit 0
    ;;
  list|ls)
    CMD="list"
    ;;
  backup|restore|exec|restart|redeploy)
    ;;
  *)
    echo "[db-ops] Error: Unknown subcommand '$CMD' (expected: list|backup|restore|exec|restart|redeploy)" >&2
    usage >&2
    exit 1
    ;;
esac

DB_ENV=""
ENV_FILE_OVERRIDE=""
BACKUP_DIR_OVERRIDE=""
NOTE=""
KEEP_COUNT="10"
FILE_INPUT=""
SQL_INPUT=""
READ_STDIN=false
SINGLE_TX=true
PULL_IMAGE=false
PRE_BACKUP=true
AUTO_YES=false
LAST_SNAPSHOT_FILE=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --env|-e)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --env requires a value" >&2; exit 1; }
      DB_ENV="$1"
      ;;
    --env-file)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --env-file requires a value" >&2; exit 1; }
      ENV_FILE_OVERRIDE="$1"
      ;;
    --backup-dir)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --backup-dir requires a value" >&2; exit 1; }
      BACKUP_DIR_OVERRIDE="$1"
      ;;
    --note)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --note requires a value" >&2; exit 1; }
      NOTE="$1"
      ;;
    --keep)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --keep requires a value" >&2; exit 1; }
      KEEP_COUNT="$1"
      ;;
    --file|-f)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --file requires a value" >&2; exit 1; }
      FILE_INPUT="$1"
      ;;
    --sql)
      shift
      [ "$#" -gt 0 ] || { echo "[db-ops] Error: --sql requires a value" >&2; exit 1; }
      SQL_INPUT="$1"
      ;;
    --stdin)
      READ_STDIN=true
      ;;
    --no-tx)
      SINGLE_TX=false
      ;;
    --pull)
      PULL_IMAGE=true
      ;;
    --no-pre-backup)
      PRE_BACKUP=false
      ;;
    -y|--yes)
      AUTO_YES=true
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[db-ops] Error: Unknown argument '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

if [ -z "$DB_ENV" ]; then
  echo "[db-ops] Error: --env <test|prd> is required." >&2
  exit 1
fi
if ! [[ "$DB_ENV" =~ ^[A-Za-z0-9._-]+$ ]]; then
  echo "[db-ops] Error: Invalid --env '$DB_ENV'." >&2
  exit 1
fi

if [ -n "$ENV_FILE_OVERRIDE" ]; then
  ENV_FILE="$ENV_FILE_OVERRIDE"
else
  ENV_FILE="$DEPLOY_DIR/db/.env.${DB_ENV}"
fi

if [ -n "$BACKUP_DIR_OVERRIDE" ]; then
  BACKUP_DIR="$BACKUP_DIR_OVERRIDE"
else
  BACKUP_DIR="$ROOT_DIR/backups/${DB_ENV}"
fi

abs_path() {
  local p="$1"
  echo "$(cd "$(dirname "$p")" && pwd)/$(basename "$p")"
}

load_db_env_config() {
  if [ ! -f "$ENV_FILE" ]; then
    echo "[db-ops] Error: Missing env file: $ENV_FILE" >&2
    exit 1
  fi
  # Resolve to absolute path so `docker compose --env-file` works after `cd deploy/db`.
  ENV_FILE="$(abs_path "$ENV_FILE")"
  unset COMPOSE_PROJECT_NAME
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a

  PROJECT_NAME="${COMPOSE_PROJECT_NAME:-localdex-db-${DB_ENV}}"
  CONTAINER_NAME="${PROJECT_NAME}-postgres-1"
}

container_exists() {
  docker ps -a --format '{{.Names}}' | grep -qx "$CONTAINER_NAME"
}

container_running() {
  docker ps --format '{{.Names}}' | grep -qx "$CONTAINER_NAME"
}

inspect_container_id() {
  docker inspect --format '{{.Id}}' "$CONTAINER_NAME" 2>/dev/null | cut -c1-12 || true
}

inspect_pg_data_mount() {
  docker inspect --format '{{range .Mounts}}{{if eq .Destination "/var/lib/postgresql/data"}}{{.Type}}:{{if .Name}}{{.Name}}{{else}}{{.Source}}{{end}}{{end}}{{end}}' "$CONTAINER_NAME" 2>/dev/null || true
}

load_db_env() {
  load_db_env_config
  if ! container_running; then
    echo "[db-ops] Error: PostgreSQL container '${CONTAINER_NAME}' is not running." >&2
    exit 1
  fi
}

wait_pg_ready() {
  echo "[db-ops] Waiting for PostgreSQL (${CONTAINER_NAME}) to become ready..."
  local ok=false
  for _ in $(seq 1 30); do
    if container_running && docker exec "${CONTAINER_NAME}" pg_isready -U "${PG_USER}" -d "${PG_DB}" >/dev/null 2>&1; then
      echo "[db-ops] PostgreSQL (${CONTAINER_NAME}) is ready."
      ok=true
      break
    fi
    sleep 1
  done
  if [ "$ok" != true ]; then
    echo "[db-ops] Error: PostgreSQL (${CONTAINER_NAME}) failed readiness check; recent logs:" >&2
    (
      unset COMPOSE_PROJECT_NAME
      cd "$DEPLOY_DIR/db"
      docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" logs --tail=50 postgres
    ) >&2 || true
    exit 1
  fi
}

print_row_counts() {
  docker exec -e PGPASSWORD="${PG_PASSWORD}" "${CONTAINER_NAME}" \
    psql -U "${PG_USER}" -d "${PG_DB}" -c "
      SELECT 'pokemon' AS tbl, count(*) FROM pokemon
      UNION ALL SELECT 'pokemon_forms', count(*) FROM pokemon_forms
      UNION ALL SELECT 'moves', count(*) FROM moves
      UNION ALL SELECT 'abilities', count(*) FROM abilities
      UNION ALL SELECT 'items', count(*) FROM items
      UNION ALL SELECT 'champions_usage_pokemon', count(*) FROM champions_usage_pokemon;
    "
}

create_safety_snapshot() {
  local label="$1"
  mkdir -p "$BACKUP_DIR"
  chmod 700 "$BACKUP_DIR"
  local stamp safety_file tmp_file toc_lines
  stamp="$(TZ=Asia/Shanghai date +%Y%m%d-%H%M%S)"
  safety_file="${BACKUP_DIR}/${PG_DB}-${stamp}-${label}.dump"
  tmp_file="${safety_file}.tmp"
  CLEANUP_FILES+=("$tmp_file")

  echo "[db-ops] Creating safety ${label} snapshot -> ${safety_file}..."
  docker exec -e PGPASSWORD="${PG_PASSWORD}" "${CONTAINER_NAME}" \
    pg_dump -U "${PG_USER}" -d "${PG_DB}" -Fc --no-owner --no-privileges \
    > "${tmp_file}"

  # Verify dump TOC before touching the database or container so we never proceed
  # with a truncated/empty snapshot.
  toc_lines="$(docker exec -i "${CONTAINER_NAME}" pg_restore -l < "${tmp_file}" | wc -l | tr -d ' ')"
  if [ "${toc_lines}" -lt 5 ]; then
    rm -f "${tmp_file}"
    echo "[db-ops] Error: Safety snapshot verification failed (TOC lines=${toc_lines}); aborting." >&2
    exit 1
  fi

  mv "${tmp_file}" "${safety_file}"
  chmod 600 "${safety_file}"
  LAST_SNAPSHOT_FILE="${safety_file}"
  echo "[db-ops] Safety snapshot saved ($(du -h "${safety_file}" | awk '{print $1}'), TOC items=${toc_lines})."
}

cmd_list() {
  echo "=== AVAILABLE BACKUPS (${BACKUP_DIR}) ==="
  if [ ! -d "$BACKUP_DIR" ]; then
    echo "(backup directory does not exist yet)"
    return 0
  fi
  local found
  found="$(ls -lh -t "${BACKUP_DIR}"/*.dump 2>/dev/null || true)"
  if [ -z "$found" ]; then
    echo "(no .dump backups found)"
  else
    echo "$found"
  fi
}

cmd_backup() {
  if ! [[ "$KEEP_COUNT" =~ ^[0-9]+$ ]]; then
    echo "[db-ops] Error: --keep must be a non-negative integer, got '${KEEP_COUNT}'." >&2
    exit 1
  fi
  if [ -n "$NOTE" ] && ! [[ "$NOTE" =~ ^[A-Za-z0-9._-]+$ ]]; then
    echo "[db-ops] Error: Invalid --note '${NOTE}' (allowed characters: A-Z, a-z, 0-9, ., _, -)." >&2
    exit 1
  fi

  load_db_env

  mkdir -p "$BACKUP_DIR"
  chmod 700 "$BACKUP_DIR"

  local stamp suffix filename backup_file tmp_file toc_lines
  stamp="$(TZ=Asia/Shanghai date +%Y%m%d-%H%M%S)"
  suffix=""
  if [ -n "$NOTE" ]; then
    suffix="-${NOTE}"
  fi
  filename="${PG_DB}-${stamp}${suffix}.dump"
  backup_file="${BACKUP_DIR}/${filename}"
  tmp_file="${backup_file}.tmp"

  echo "[db-ops] Dumping ${PG_DB} from ${CONTAINER_NAME} -> ${backup_file}..."
  docker exec -e PGPASSWORD="${PG_PASSWORD}" "${CONTAINER_NAME}" \
    pg_dump -U "${PG_USER}" -d "${PG_DB}" -Fc --no-owner --no-privileges \
    > "${tmp_file}"

  toc_lines="$(docker exec -i "${CONTAINER_NAME}" pg_restore -l < "${tmp_file}" | wc -l | tr -d ' ')"
  if [ "${toc_lines}" -lt 5 ]; then
    rm -f "${tmp_file}"
    echo "[db-ops] Error: Backup verification failed (TOC lines=${toc_lines})." >&2
    exit 1
  fi

  mv "${tmp_file}" "${backup_file}"
  chmod 600 "${backup_file}"

  if [ "${KEEP_COUNT}" -gt 0 ]; then
    local old_files
    old_files="$(ls -1t "${BACKUP_DIR}"/*.dump 2>/dev/null | tail -n +$((KEEP_COUNT + 1)) || true)"
    if [ -n "$old_files" ]; then
      echo "[db-ops] Pruning old backups beyond keep=${KEEP_COUNT}:"
      echo "$old_files" | while IFS= read -r f; do
        echo "  rm ${f}"
        rm -f "${f}"
      done
    fi
  fi

  echo "=== BACKUP COMPLETED ==="
  echo "Env:       ${DB_ENV}"
  echo "Container: ${CONTAINER_NAME}"
  echo "File:      ${filename}"
  echo "Size:      $(du -h "${backup_file}" | awk '{print $1}')"
  echo "TOC items: ${toc_lines}"
  cmd_list
}

cmd_restore() {
  if [ -z "$FILE_INPUT" ]; then
    echo "[db-ops] Error: --file <filename|latest> is required for restore." >&2
    exit 1
  fi
  if ! [[ "$FILE_INPUT" =~ ^[A-Za-z0-9._-]+$ ]] || [[ "$FILE_INPUT" == *".."* ]]; then
    echo "[db-ops] Error: Invalid --file '${FILE_INPUT}' (must be 'latest' or a plain filename without slashes)." >&2
    exit 1
  fi

  load_db_env

  local target_file toc_lines
  if [ "$FILE_INPUT" = "latest" ]; then
    target_file="$(ls -1t "${BACKUP_DIR}"/*.dump 2>/dev/null | head -n 1 || true)"
    if [ -z "$target_file" ]; then
      echo "[db-ops] Error: No .dump backup found in ${BACKUP_DIR}." >&2
      exit 1
    fi
  else
    target_file="${BACKUP_DIR}/${FILE_INPUT}"
    if [ ! -f "$target_file" ]; then
      echo "[db-ops] Error: Backup file not found: ${target_file}" >&2
      cmd_list >&2
      exit 1
    fi
  fi

  echo "[db-ops] Validating target backup archive: ${target_file}"
  toc_lines="$(docker exec -i "${CONTAINER_NAME}" pg_restore -l < "${target_file}" | wc -l | tr -d ' ')"
  if [ "${toc_lines}" -lt 5 ]; then
    echo "[db-ops] Error: Target backup archive appears invalid (TOC lines=${toc_lines})." >&2
    exit 1
  fi

  if [ "$AUTO_YES" != true ]; then
    if [ ! -t 0 ]; then
      echo "[db-ops] Error: Refusing non-interactive restore without --yes." >&2
      exit 1
    fi
    echo "WARNING: About to overwrite PostgreSQL database '${PG_DB}' (${CONTAINER_NAME}) with:"
    echo "  ${target_file}"
    printf "Type RESTORE to confirm: "
    local reply
    read -r reply
    if [ "$reply" != "RESTORE" ]; then
      echo "[db-ops] Aborted."
      exit 1
    fi
  fi

  if [ "$PRE_BACKUP" = true ]; then
    create_safety_snapshot "pre-restore"
  fi

  echo "[db-ops] Restoring ${target_file} into ${PG_DB} (${CONTAINER_NAME})..."
  docker exec -i -e PGPASSWORD="${PG_PASSWORD}" "${CONTAINER_NAME}" \
    pg_restore -U "${PG_USER}" -d "${PG_DB}" \
      --clean --if-exists --no-owner --no-privileges \
      --single-transaction --exit-on-error \
    < "${target_file}"

  echo "=== RESTORE COMPLETED & ROW COUNT CHECK ==="
  echo "Env:      ${DB_ENV}"
  echo "Restored: $(basename "${target_file}")"
  print_row_counts
}

cmd_exec() {
  local source_count=0
  local source_desc=""
  [ -n "$SQL_INPUT" ] && source_count=$((source_count + 1))
  [ -n "$FILE_INPUT" ] && source_count=$((source_count + 1))
  [ "$READ_STDIN" = true ] && source_count=$((source_count + 1))

  if [ "$source_count" -ne 1 ]; then
    echo "[db-ops] Error: exec requires exactly one of --sql <statement>, --file <path>, or --stdin." >&2
    exit 1
  fi

  local sql_tmp
  sql_tmp="$(mktemp)"
  CLEANUP_FILES+=("$sql_tmp")
  chmod 600 "$sql_tmp"

  if [ -n "$SQL_INPUT" ]; then
    source_desc="inline --sql"
    printf '%s\n' "$SQL_INPUT" | tr -d '\r' > "$sql_tmp"
  elif [ -n "$FILE_INPUT" ]; then
    if [ ! -f "$FILE_INPUT" ]; then
      echo "[db-ops] Error: SQL file not found: ${FILE_INPUT}" >&2
      exit 1
    fi
    source_desc="file:${FILE_INPUT}"
    tr -d '\r' < "$FILE_INPUT" > "$sql_tmp"
  else
    if [ "$AUTO_YES" != true ]; then
      echo "[db-ops] Error: --stdin requires --yes (stdin is reserved for SQL payload)." >&2
      exit 1
    fi
    source_desc="stdin"
    tr -d '\r' > "$sql_tmp"
  fi

  if ! grep -q '[^[:space:]]' "$sql_tmp"; then
    echo "[db-ops] Error: SQL payload is empty." >&2
    exit 1
  fi

  load_db_env

  if [ "$AUTO_YES" != true ]; then
    if [ ! -t 0 ]; then
      echo "[db-ops] Error: Refusing non-interactive SQL exec without --yes." >&2
      exit 1
    fi
    echo "WARNING: About to execute SQL (${source_desc}) against PostgreSQL '${PG_DB}' (${CONTAINER_NAME})."
    printf "Type EXEC to confirm: "
    local reply
    read -r reply
    if [ "$reply" != "EXEC" ]; then
      echo "[db-ops] Aborted."
      exit 1
    fi
  fi

  if [ "$PRE_BACKUP" = true ]; then
    create_safety_snapshot "pre-exec"
  fi

  local psql_args=(-U "${PG_USER}" -d "${PG_DB}" -v ON_ERROR_STOP=1)
  local tx_mode="single-transaction"
  if [ "$SINGLE_TX" = true ]; then
    psql_args+=(--single-transaction)
  else
    tx_mode="no-tx"
  fi

  local line_count byte_count
  line_count="$(wc -l < "$sql_tmp" | tr -d ' ')"
  byte_count="$(wc -c < "$sql_tmp" | tr -d ' ')"
  echo "[db-ops] Executing SQL (${source_desc}, ${line_count} lines, ${byte_count} bytes, mode=${tx_mode}) on ${PG_DB} (${CONTAINER_NAME})..."

  docker exec -i -e PGPASSWORD="${PG_PASSWORD}" "${CONTAINER_NAME}" \
    psql "${psql_args[@]}" < "$sql_tmp"

  echo "=== SQL EXEC COMPLETED ==="
  echo "Env:       ${DB_ENV}"
  echo "Container: ${CONTAINER_NAME}"
  echo "Source:    ${source_desc}"
  echo "Mode:      ${tx_mode}"
}

cmd_restart() {
  load_db_env_config

  if ! container_exists; then
    echo "[db-ops] Error: PostgreSQL container '${CONTAINER_NAME}' does not exist (use 'redeploy' to create it)." >&2
    exit 1
  fi

  if [ "$PRE_BACKUP" = true ] && ! container_running; then
    echo "[db-ops] Error: PostgreSQL container '${CONTAINER_NAME}' is not running, so pre-restart backup cannot run." >&2
    echo "         Pass --no-pre-backup only if performing emergency recovery on a stopped container." >&2
    exit 1
  fi

  if [ "$AUTO_YES" != true ]; then
    if [ ! -t 0 ]; then
      echo "[db-ops] Error: Refusing non-interactive restart without --yes." >&2
      exit 1
    fi
    echo "WARNING: About to restart PostgreSQL container '${CONTAINER_NAME}' (project='${PROJECT_NAME}', persistent volume untouched)."
    printf "Type RESTART to confirm: "
    local reply
    read -r reply
    if [ "$reply" != "RESTART" ]; then
      echo "[db-ops] Aborted."
      exit 1
    fi
  fi

  local old_id old_mount
  old_id="$(inspect_container_id)"
  old_mount="$(inspect_pg_data_mount)"

  if [ "$PRE_BACKUP" = true ]; then
    create_safety_snapshot "pre-restart"
  fi

  echo "[db-ops] Restarting existing PostgreSQL container ${CONTAINER_NAME} (${old_id})..."
  (
    unset COMPOSE_PROJECT_NAME
    cd "$DEPLOY_DIR/db"
    docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" restart postgres
  )

  wait_pg_ready

  local new_id new_mount
  new_id="$(inspect_container_id)"
  new_mount="$(inspect_pg_data_mount)"

  echo "=== RESTART COMPLETED & ROW COUNT CHECK ==="
  echo "Env:          ${DB_ENV}"
  echo "Project:      ${PROJECT_NAME}"
  echo "Container:    ${CONTAINER_NAME} (${old_id} -> ${new_id})"
  echo "Data mount:   ${new_mount}"
  echo "Pre-backup:   ${LAST_SNAPSHOT_FILE:-(skipped)}"
  print_row_counts
}

cmd_redeploy() {
  load_db_env_config

  local compose_file="$DEPLOY_DIR/db/docker-compose.yml"
  local schema_file="$ROOT_DIR/backend/schema/schema.postgres.sql"
  if [ ! -f "$compose_file" ]; then
    echo "[db-ops] Error: Missing compose file: ${compose_file}" >&2
    exit 1
  fi
  # Guard bind-mount source before removing the old container so Docker never
  # creates an empty directory at schema.postgres.sql and breaks container start.
  if [ ! -f "$schema_file" ]; then
    echo "[db-ops] Error: Missing schema bind-mount file: ${schema_file}; aborting before removing old container." >&2
    exit 1
  fi

  local had_container=false
  local old_id="(none)"
  local old_mount=""
  if container_exists; then
    had_container=true
    old_id="$(inspect_container_id)"
    old_mount="$(inspect_pg_data_mount)"

    # Verify the existing container belongs to the same Compose project so
    # `docker compose -p ... up -d` cannot accidentally attach a fresh empty volume.
    local existing_project
    existing_project="$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$CONTAINER_NAME" 2>/dev/null || true)"
    if [ -n "$existing_project" ] && [ "$existing_project" != "$PROJECT_NAME" ]; then
      echo "[db-ops] Error: Existing container '${CONTAINER_NAME}' belongs to Compose project '${existing_project}', expected '${PROJECT_NAME}'. Aborting to protect persistent volume." >&2
      exit 1
    fi
  fi

  if [ "$PRE_BACKUP" = true ] && ! container_running; then
    echo "[db-ops] Error: PostgreSQL container '${CONTAINER_NAME}' is not running, so pre-redeploy backup cannot run." >&2
    echo "         Pass --no-pre-backup only if performing emergency recovery on a stopped/missing container." >&2
    exit 1
  fi

  if [ "$AUTO_YES" != true ]; then
    if [ ! -t 0 ]; then
      echo "[db-ops] Error: Refusing non-interactive redeploy without --yes." >&2
      exit 1
    fi
    echo "WARNING: About to remove old PostgreSQL container '${CONTAINER_NAME}' (${old_id}) and start a new one (project='${PROJECT_NAME}', persistent volume '${old_mount:-pg_data}' preserved)."
    printf "Type REDEPLOY to confirm: "
    local reply
    read -r reply
    if [ "$reply" != "REDEPLOY" ]; then
      echo "[db-ops] Aborted."
      exit 1
    fi
  fi

  if [ "$PRE_BACKUP" = true ]; then
    create_safety_snapshot "pre-redeploy"
  fi

  # Pull image BEFORE stopping/removing the old container so registry issues
  # never leave the database down.
  if [ "$PULL_IMAGE" = true ]; then
    echo "[db-ops] Pulling latest PostgreSQL image before container recreation..."
    (
      unset COMPOSE_PROJECT_NAME
      cd "$DEPLOY_DIR/db"
      docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" pull postgres
    )
  fi

  # Never run `docker compose down` (which tries to delete shared `localdex-net`)
  # and never pass `-v` (which would delete `<project>_pg_data`).
  (
    unset COMPOSE_PROJECT_NAME
    cd "$DEPLOY_DIR/db"
    if [ "$had_container" = true ]; then
      echo "[db-ops] Stopping old container ${CONTAINER_NAME} (${old_id})..."
      docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" stop postgres
      echo "[db-ops] Removing old container ${CONTAINER_NAME} (preserving persistent volume & network)..."
      docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" rm -f postgres
    fi
    echo "[db-ops] Starting new PostgreSQL container for project '${PROJECT_NAME}'..."
    docker compose -p "${PROJECT_NAME}" --env-file "${ENV_FILE}" up -d postgres
  )

  wait_pg_ready

  local new_id new_mount
  new_id="$(inspect_container_id)"
  new_mount="$(inspect_pg_data_mount)"

  if [ -n "$old_mount" ] && [ "$new_mount" != "$old_mount" ]; then
    echo "[db-ops] Error: Data mount changed unexpectedly (${old_mount} -> ${new_mount})! Check volume configuration immediately." >&2
    exit 1
  fi

  echo "=== REDEPLOY COMPLETED & ROW COUNT CHECK ==="
  echo "Env:          ${DB_ENV}"
  echo "Project:      ${PROJECT_NAME}"
  echo "Container:    ${CONTAINER_NAME} (${old_id} -> ${new_id})"
  echo "Data mount:   ${new_mount}"
  echo "Image pulled: ${PULL_IMAGE}"
  echo "Pre-backup:   ${LAST_SNAPSHOT_FILE:-(skipped)}"
  print_row_counts
}

case "$CMD" in
  list)     cmd_list ;;
  backup)   cmd_backup ;;
  restore)  cmd_restore ;;
  exec)     cmd_exec ;;
  restart)  cmd_restart ;;
  redeploy) cmd_redeploy ;;
esac
