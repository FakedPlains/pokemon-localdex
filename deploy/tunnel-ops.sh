#!/usr/bin/env bash
set -euo pipefail

# Standalone Cloudflare Named Tunnel (`cloudflared`) ops helper for VPS
# (Can be invoked directly on the VPS over SSH or called by GitHub Actions workflows.)
#
# Usage:
#   ./deploy/tunnel-ops.sh status   [--env-file <path>]
#   ./deploy/tunnel-ops.sh logs     [--tail <N>] [--env-file <path>]
#   ./deploy/tunnel-ops.sh restart  [--env-file <path>]
#   ./deploy/tunnel-ops.sh redeploy [--pull] [--env-file <path>]
#
# Options:
#   --tail <N>          Number of recent log lines to print for `logs` (1..1000, default: 100)
#   --pull              Pull latest cloudflared image before recreating the container (`redeploy`)
#   --env-file <path>   Tunnel env file path (default: deploy/tunnel/.env)
#   -h, --help          Show this help message

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_DIR="$ROOT_DIR/deploy"
SVC_DIR="$DEPLOY_DIR/tunnel"
CONTAINER_NAME="pokemon-localdex-tunnel"

usage() {
  sed -n '4,16p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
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
  status|logs|restart|redeploy)
    ;;
  *)
    echo "[tunnel-ops] Error: Unknown subcommand '$CMD' (expected: status|logs|restart|redeploy)" >&2
    usage >&2
    exit 1
    ;;
esac

TAIL_LINES="100"
PULL_IMAGE=false
ENV_FILE="$SVC_DIR/.env"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --tail|-n)
      shift
      [ "$#" -gt 0 ] || { echo "[tunnel-ops] Error: --tail requires a value" >&2; exit 1; }
      TAIL_LINES="$1"
      ;;
    --pull)
      PULL_IMAGE=true
      ;;
    --env-file|-e)
      shift
      [ "$#" -gt 0 ] || { echo "[tunnel-ops] Error: --env-file requires a value" >&2; exit 1; }
      ENV_FILE="$1"
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[tunnel-ops] Error: Unknown argument '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

abs_path() {
  local p="$1"
  echo "$(cd "$(dirname "$p")" && pwd)/$(basename "$p")"
}

resolve_env_file() {
  if [ -f "$ENV_FILE" ]; then
    ENV_FILE="$(abs_path "$ENV_FILE")"
  elif [ -f "$SVC_DIR/$ENV_FILE" ]; then
    ENV_FILE="$(abs_path "$SVC_DIR/$ENV_FILE")"
  else
    echo "[tunnel-ops] Error: Missing env file: $ENV_FILE" >&2
    echo "             Run: cp deploy/tunnel/.env.example deploy/tunnel/.env" >&2
    exit 1
  fi
}

load_env() {
  resolve_env_file
  unset COMPOSE_PROJECT_NAME
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
  EDGE_DOCKER_NETWORK="${EDGE_DOCKER_NETWORK:-localdex-edge-net}"
}

compose() {
  (
    unset COMPOSE_PROJECT_NAME
    cd "$SVC_DIR"
    docker compose --env-file "$ENV_FILE" "$@"
  )
}

ensure_edge_network() {
  local net="$1"
  if ! docker network inspect "$net" >/dev/null 2>&1; then
    echo "[tunnel-ops] Creating edge Docker network '${net}'..."
    docker network create "$net" >/dev/null
  fi
}

is_running() {
  [ "$(docker inspect -f '{{.State.Running}}' "$CONTAINER_NAME" 2>/dev/null || true)" = "true" ]
}

wait_healthy() {
  echo "[tunnel-ops] Waiting for ${CONTAINER_NAME} to establish Cloudflare Tunnel connection..."
  local status=""
  for _ in $(seq 1 45); do
    status="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$CONTAINER_NAME" 2>/dev/null || true)"
    if [ "$status" = "healthy" ]; then
      echo "[tunnel-ops] ${CONTAINER_NAME} is healthy (tunnel ready)."
      return 0
    fi
    if [ "$status" = "exited" ] || [ "$status" = "dead" ]; then
      break
    fi
    sleep 1
  done
  echo "[tunnel-ops] Error: ${CONTAINER_NAME} failed readiness check (last status='${status:-missing}'). Recent logs:" >&2
  compose logs --tail=50 tunnel >&2 || true
  exit 1
}

cmd_status() {
  load_env
  compose ps
  if docker inspect "$CONTAINER_NAME" >/dev/null 2>&1; then
    docker inspect -f 'container={{.Name}} status={{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}} image={{.Config.Image}} networks={{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$CONTAINER_NAME"
  else
    echo "[tunnel-ops] Container '${CONTAINER_NAME}' does not exist."
  fi
}

cmd_logs() {
  if ! [[ "$TAIL_LINES" =~ ^[0-9]+$ ]] || [ "$TAIL_LINES" -lt 1 ] || [ "$TAIL_LINES" -gt 1000 ]; then
    echo "[tunnel-ops] Error: --tail must be an integer between 1 and 1000, got '${TAIL_LINES}'." >&2
    exit 1
  fi
  load_env
  compose logs --tail="$TAIL_LINES" tunnel
}

cmd_restart() {
  load_env
  if ! is_running; then
    echo "[tunnel-ops] Error: ${CONTAINER_NAME} is not running; run './deploy/tunnel-ops.sh redeploy' instead." >&2
    exit 1
  fi
  echo "[tunnel-ops] Restarting ${CONTAINER_NAME}..."
  compose restart tunnel
  wait_healthy
}

cmd_redeploy() {
  load_env
  ensure_edge_network "$EDGE_DOCKER_NETWORK"
  if [ "$PULL_IMAGE" = true ]; then
    echo "[tunnel-ops] Pulling cloudflared image..."
    compose pull
  fi
  echo "[tunnel-ops] Recreating ${CONTAINER_NAME} on network '${EDGE_DOCKER_NETWORK}'..."
  compose up -d --force-recreate --remove-orphans
  wait_healthy
  cmd_status
}

case "$CMD" in
  status)   cmd_status ;;
  logs)     cmd_logs ;;
  restart)  cmd_restart ;;
  redeploy) cmd_redeploy ;;
esac
