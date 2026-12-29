#!/usr/bin/env bash
set -euo pipefail

# Independent modular VPS deployment script (GHCR / official image pull — zero on-server compilation)
#
# Each service owns its own compose file & .env config under deploy/<service>/:
#   deploy/db/       (Unified single-instance PostgreSQL 16 template; launch per env with --name & --env-file)
#   deploy/api/      (Go API -> GHCR; internal-only on localdex-net + localdex-edge-net, no host ports)
#   deploy/worker/   (Scheduled background worker -> GHCR; localdex-net)
#   deploy/caddy/    (EdgeOne HTTPS origin proxy -> Caddy; localdex-edge-net only)
#   deploy/tunnel/   (Cloudflare Named Tunnel -> cloudflared; localdex-edge-net only)
#
# Usage:
#   ./deploy/deploy.sh db --name localdex-db-prd  --env-file deploy/db/.env.prd   # Start prd PG & create localdex-net
#   ./deploy/deploy.sh db --name localdex-db-test --env-file deploy/db/.env.test  # Start isolated test PG
#   ./deploy/deploy.sh db                                                         # Start PG using deploy/db/.env
#   ./deploy/deploy.sh api                       # Pull & restart API only
#   ./deploy/deploy.sh worker                    # Pull & restart Worker only
#   ./deploy/deploy.sh caddy                     # Pull, validate & restart Caddy edge proxy
#   ./deploy/deploy.sh tunnel                    # Pull & restart Cloudflare Tunnel
#   ./deploy/deploy.sh                           # Deploy all backend app services (api + worker)
#   ./deploy/deploy.sh api --tag sha-abc1234     # Deploy or rollback API to specific GHCR tag
#   ./deploy/deploy.sh --tag sha-abc1234         # Deploy or rollback all backend app services to tag
#
# Backwards-compatible flags:
#   --init-db          (alias for `db`)
#   --service <name>   (alias for positional service name: db|api|worker|caddy|tunnel)

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_DIR="$ROOT_DIR/deploy"

TAG_OVERRIDE=""
NAME_OVERRIDE=""
ENV_FILE_OVERRIDE=""
TARGETS=()

usage() {
  sed -n '4,27p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    db|api|worker|caddy|tunnel|all)
      TARGETS+=("$1")
      ;;
    crawler)
      echo "[deploy] Note: 'crawler' service was renamed to 'worker'; deploying 'worker'." >&2
      TARGETS+=("worker")
      ;;
    --init-db)
      TARGETS+=("db")
      ;;
    --tag)
      shift
      if [ "$#" -eq 0 ]; then
        echo "[deploy] Error: --tag requires a value" >&2
        exit 1
      fi
      TAG_OVERRIDE="$1"
      ;;
    -p|--name)
      shift
      if [ "$#" -eq 0 ]; then
        echo "[deploy] Error: --name requires a Compose project name" >&2
        exit 1
      fi
      NAME_OVERRIDE="$1"
      ;;
    -e|--env-file)
      shift
      if [ "$#" -eq 0 ]; then
        echo "[deploy] Error: --env-file requires a file path" >&2
        exit 1
      fi
      ENV_FILE_OVERRIDE="$1"
      ;;
    --service)
      shift
      if [ "$#" -eq 0 ]; then
        echo "[deploy] Error: --service requires a value (db|api|worker|caddy|tunnel)" >&2
        exit 1
      fi
      if [ "$1" = "crawler" ]; then
        echo "[deploy] Note: 'crawler' service was renamed to 'worker'; deploying 'worker'." >&2
        TARGETS+=("worker")
      else
        TARGETS+=("$1")
      fi
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[deploy] Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

# Default target: all stateless backend app services (db, caddy & tunnel are managed independently)
if [ "${#TARGETS[@]}" -eq 0 ]; then
  TARGETS=("api" "worker")
else
  EXPANDED=()
  for t in "${TARGETS[@]}"; do
    if [ "$t" = "all" ]; then
      EXPANDED+=("api" "worker")
    else
      EXPANDED+=("$t")
    fi
  done
  TARGETS=("${EXPANDED[@]}")
fi

if [ "${#TARGETS[@]}" -gt 1 ] && { [ -n "$NAME_OVERRIDE" ] || [ -n "$ENV_FILE_OVERRIDE" ]; }; then
  echo "[deploy] Error: --name and --env-file can only be used with a single service target (e.g. 'db')." >&2
  exit 1
fi

abs_path() {
  local p="$1"
  echo "$(cd "$(dirname "$p")" && pwd)/$(basename "$p")"
}

resolve_env_file() {
  local svc="$1"
  if [ -z "$ENV_FILE_OVERRIDE" ]; then
    local default_env="$DEPLOY_DIR/$svc/.env"
    if [ ! -f "$default_env" ]; then
      echo "[deploy] Error: Missing $default_env" >&2
      echo "         Run: cp deploy/$svc/.env.example deploy/$svc/.env" >&2
      echo "         Or pass --env-file <path> (e.g. deploy/$svc/.env.prd)" >&2
      exit 1
    fi
    echo "$default_env"
    return
  fi

  if [ -f "$ENV_FILE_OVERRIDE" ]; then
    abs_path "$ENV_FILE_OVERRIDE"
  elif [ -f "$DEPLOY_DIR/$svc/$ENV_FILE_OVERRIDE" ]; then
    abs_path "$DEPLOY_DIR/$svc/$ENV_FILE_OVERRIDE"
  else
    echo "[deploy] Error: Env file not found: $ENV_FILE_OVERRIDE" >&2
    exit 1
  fi
}

require_network() {
  local net="${1:-localdex-net}"
  if ! docker network inspect "$net" >/dev/null 2>&1; then
    echo "[deploy] Error: Docker network '${net}' does not exist." >&2
    echo "         Start the corresponding DB instance via './deploy/deploy.sh db --name ... --env-file ...' first," >&2
    echo "         or run 'docker network create ${net}' (if using an external DB)." >&2
    exit 1
  fi
}

ensure_network() {
  local net="${1:-localdex-edge-net}"
  if ! docker network inspect "$net" >/dev/null 2>&1; then
    echo "[deploy] Creating Docker network '${net}'..."
    docker network create "$net" >/dev/null
  fi
}

prune_stale_dangling_images() {
  # Gently remove dangling images older than 7 days to keep small VPS disks healthy
  # while preserving recent images for fast rollbacks.
  docker image prune -f --filter "until=168h" >/dev/null 2>&1 || true
}

wait_http() {
  local label="$1"
  local url="$2"
  local svc_dir="$3"
  local svc_name="$4"
  local env_file="$5"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  echo "[deploy] Waiting for $label health check on $url..."
  local ok=false
  for _ in $(seq 1 20); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      echo "[deploy] $label is healthy ($url)"
      ok=true
      break
    fi
    sleep 1
  done
  if [ "$ok" != true ]; then
    echo "[deploy] $label health check failed; recent logs:" >&2
    (cd "$svc_dir" && docker compose "${project_args[@]}" --env-file "$env_file" logs --tail=50 "$svc_name")
    exit 1
  fi
}

# Wait for a container that exposes no host port (e.g. API, Caddy, Tunnel) to become healthy.
# When probe_url is provided, also run an immediate in-container curl probe so deploys succeed
# within ~1-2s instead of waiting for Docker's 30s healthcheck interval.
wait_container_healthy() {
  local label="$1"
  local container_name="$2"
  local svc_dir="$3"
  local svc_name="$4"
  local env_file="$5"
  local probe_url="${6:-}"
  local max_wait="${7:-30}"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  echo "[deploy] Waiting for $label container (${container_name}) health check..."
  local ok=false
  local status=""
  for _ in $(seq 1 "$max_wait"); do
    status="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_name" 2>/dev/null || true)"
    if [ "$status" = "healthy" ]; then
      echo "[deploy] $label is healthy (docker healthcheck)"
      ok=true
      break
    fi
    if [ -n "$probe_url" ] && [ "$(docker inspect -f '{{.State.Running}}' "$container_name" 2>/dev/null || true)" = "true" ]; then
      if docker exec "$container_name" curl -fsS "$probe_url" >/dev/null 2>&1; then
        echo "[deploy] $label is healthy (in-container probe $probe_url)"
        ok=true
        break
      fi
    fi
    if [ "$status" = "exited" ] || [ "$status" = "dead" ]; then
      break
    fi
    sleep 1
  done
  if [ "$ok" != true ]; then
    echo "[deploy] $label health check failed (status='${status:-missing}'); recent logs:" >&2
    (cd "$svc_dir" && docker compose "${project_args[@]}" --env-file "$env_file" logs --tail=50 "$svc_name")
    exit 1
  fi
}

deploy_db() {
  local svc_dir="$DEPLOY_DIR/db"
  local env_file
  env_file="$(resolve_env_file "db")"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  echo "[deploy] Starting standalone PostgreSQL instance (env=${env_file}${NAME_OVERRIDE:+, name=${NAME_OVERRIDE}})..."
  (
    unset COMPOSE_PROJECT_NAME
    cd "$svc_dir"
    docker compose "${project_args[@]}" --env-file "$env_file" up -d
    docker compose "${project_args[@]}" --env-file "$env_file" ps
  )
}

deploy_api() {
  local svc_dir="$DEPLOY_DIR/api"
  local env_file
  env_file="$(resolve_env_file "api")"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  (
    unset COMPOSE_PROJECT_NAME
    cd "$svc_dir"
    # shellcheck disable=SC1090
    set -a && source "$env_file" && set +a
    require_network "${DOCKER_NETWORK:-localdex-net}"
    ensure_network "${EDGE_DOCKER_NETWORK:-localdex-edge-net}"
    if [ -n "$TAG_OVERRIDE" ]; then
      export IMAGE_TAG="$TAG_OVERRIDE"
    fi
    echo "[deploy] Pulling & starting API (tag=${IMAGE_TAG:-latest}, data_net=${DOCKER_NETWORK:-localdex-net}, edge_net=${EDGE_DOCKER_NETWORK:-localdex-edge-net})..."
    docker compose "${project_args[@]}" --env-file "$env_file" pull
    docker compose "${project_args[@]}" --env-file "$env_file" up -d --remove-orphans
    wait_container_healthy "API" "pokemon-localdex-api" "$svc_dir" "api" "$env_file" "http://127.0.0.1:3030/api/health" 30
    prune_stale_dangling_images
  )
}

deploy_worker() {
  local svc_dir="$DEPLOY_DIR/worker"
  local env_file
  env_file="$(resolve_env_file "worker")"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  (
    unset COMPOSE_PROJECT_NAME
    cd "$svc_dir"
    # shellcheck disable=SC1090
    set -a && source "$env_file" && set +a
    require_network "${DOCKER_NETWORK:-localdex-net}"
    if [ -n "$TAG_OVERRIDE" ]; then
      export IMAGE_TAG="$TAG_OVERRIDE"
    fi
    echo "[deploy] Pulling & starting Worker (tag=${IMAGE_TAG:-latest}, network=${DOCKER_NETWORK:-localdex-net})..."
    docker compose "${project_args[@]}" --env-file "$env_file" pull
    docker compose "${project_args[@]}" --env-file "$env_file" up -d --remove-orphans
    wait_http "Worker" "http://127.0.0.1:${WORKER_PORT:-3031}/healthz" "$svc_dir" "worker" "$env_file"
    prune_stale_dangling_images
  )
}

deploy_caddy() {
  local svc_dir="$DEPLOY_DIR/caddy"
  local env_file
  env_file="$(resolve_env_file "caddy")"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  (
    unset COMPOSE_PROJECT_NAME
    cd "$svc_dir"
    # shellcheck disable=SC1090
    set -a && source "$env_file" && set +a
    ensure_network "${EDGE_DOCKER_NETWORK:-localdex-edge-net}"
    if [ -n "$TAG_OVERRIDE" ]; then
      export CADDY_IMAGE_TAG="$TAG_OVERRIDE"
    fi
    echo "[deploy] Pulling, validating & starting Caddy (tag=${CADDY_IMAGE_TAG:-2-alpine}, edge_net=${EDGE_DOCKER_NETWORK:-localdex-edge-net})..."
    docker compose "${project_args[@]}" --env-file "$env_file" pull
    docker compose "${project_args[@]}" --env-file "$env_file" run -T --rm --no-deps --entrypoint caddy caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
    docker compose "${project_args[@]}" --env-file "$env_file" up -d --remove-orphans
    wait_container_healthy "Caddy" "pokemon-localdex-caddy" "$svc_dir" "caddy" "$env_file" "" 30
  )
}

deploy_tunnel() {
  local svc_dir="$DEPLOY_DIR/tunnel"
  local env_file
  env_file="$(resolve_env_file "tunnel")"
  local project_args=()
  if [ -n "$NAME_OVERRIDE" ]; then
    project_args=(-p "$NAME_OVERRIDE")
  fi
  (
    unset COMPOSE_PROJECT_NAME
    cd "$svc_dir"
    # shellcheck disable=SC1090
    set -a && source "$env_file" && set +a
    ensure_network "${EDGE_DOCKER_NETWORK:-localdex-edge-net}"
    if [ -n "$TAG_OVERRIDE" ]; then
      export TUNNEL_IMAGE_TAG="$TAG_OVERRIDE"
    fi
    echo "[deploy] Pulling & starting Cloudflare Tunnel (tag=${TUNNEL_IMAGE_TAG:-latest}, edge_net=${EDGE_DOCKER_NETWORK:-localdex-edge-net})..."
    docker compose "${project_args[@]}" --env-file "$env_file" pull
    docker compose "${project_args[@]}" --env-file "$env_file" up -d --remove-orphans
    wait_container_healthy "Tunnel" "pokemon-localdex-tunnel" "$svc_dir" "tunnel" "$env_file" "" 45
  )
}

for target in "${TARGETS[@]}"; do
  case "$target" in
    db) deploy_db ;;
    api) deploy_api ;;
    worker) deploy_worker ;;
    caddy) deploy_caddy ;;
    tunnel) deploy_tunnel ;;
    *)
      echo "[deploy] Unknown service: $target (expected: db|api|worker|caddy|tunnel)" >&2
      exit 1
      ;;
  esac
done
