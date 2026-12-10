#!/usr/bin/env bash
set -euo pipefail

# Manage an auto-reconnecting SSH port-forwarding tunnel daemon for the remote
# PostgreSQL test database, with automatic lifecycle cleanup when services exit.
#
# Reads settings from environment (typically loaded from backend/.env).
#
# Usage:
#   ./scripts/ensure-db-tunnel.sh run -- <cmd...>  # Ensure daemon is up, run <cmd>, and stop tunnel when all callers exit
#   ./scripts/ensure-db-tunnel.sh start            # Start standalone auto-reconnecting daemon in background
#   ./scripts/ensure-db-tunnel.sh status           # Show daemon & listener status
#   ./scripts/ensure-db-tunnel.sh stop             # Stop managed daemon and close SSH connection

ACTION="${1:-start}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${BACKEND_ENV_FILE:-$ROOT_DIR/backend/.env}"

# Load backend/.env when invoked directly outside Makefile (without overwriting caller env)
if [ -f "$ENV_FILE" ]; then
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      ''|'#'*) continue ;;
    esac
    key="${line%%=*}"
    val="${line#*=}"
    val="${val#\"}"
    val="${val%\"}"
    val="${val#\'}"
    val="${val%\'}"
    if [ -n "$key" ] && [ -z "${!key+x}" ]; then
      export "$key=$val"
    fi
  done < "$ENV_FILE"
fi

SSH_HOST="${DB_SSH_HOST:-}"
SSH_USER="${DB_SSH_USER:-}"
SSH_PORT="${DB_SSH_PORT:-22}"
SSH_KEY="${DB_SSH_KEY:-}"
LOCAL_PORT="${DB_SSH_LOCAL_PORT:-5433}"
REMOTE_HOST="${DB_SSH_REMOTE_HOST:-127.0.0.1}"
REMOTE_PORT="${DB_SSH_REMOTE_PORT:-5433}"
RECONNECT_DELAY="${DB_SSH_RECONNECT_DELAY:-3}"

STATE_PREFIX="/tmp/localdex-db-tunnel-${LOCAL_PORT}"
PID_FILE="${STATE_PREFIX}.pid"
LOG_FILE="${STATE_PREFIX}.log"
REFS_DIR="${STATE_PREFIX}.refs"
STANDALONE_MARKER="${REFS_DIR}/standalone"
LEGACY_SOCK="${STATE_PREFIX}.sock"

# Expand leading ~/ in SSH_KEY
if [[ "$SSH_KEY" == "~/"* ]]; then
  SSH_KEY="${HOME}/${SSH_KEY#\~/}"
fi

log_msg() {
  printf '%s [tunnel] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*"
}

port_listening() {
  if command -v nc >/dev/null 2>&1; then
    nc -z 127.0.0.1 "$LOCAL_PORT" >/dev/null 2>&1
  else
    (exec 3<>"/dev/tcp/127.0.0.1/$LOCAL_PORT") >/dev/null 2>&1
  fi
}

ssh_target() {
  if [ -n "$SSH_USER" ]; then
    echo "${SSH_USER}@${SSH_HOST}"
  else
    echo "${SSH_HOST}"
  fi
}

daemon_pid() {
  if [ -f "$PID_FILE" ]; then
    local pid
    pid="$(cat "$PID_FILE" 2>/dev/null || true)"
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
      echo "$pid"
      return 0
    fi
    rm -f "$PID_FILE"
  fi
  return 1
}

prune_dead_refs() {
  [ -d "$REFS_DIR" ] || return 0
  local f base
  for f in "$REFS_DIR"/pid.*; do
    [ -e "$f" ] || continue
    base="${f##*.}"
    if ! kill -0 "$base" 2>/dev/null; then
      rm -f "$f"
    fi
  done
}

active_ref_count() {
  prune_dead_refs
  [ -d "$REFS_DIR" ] || { echo 0; return 0; }
  local count=0
  local f
  for f in "$REFS_DIR"/*; do
    [ -e "$f" ] || continue
    count=$((count + 1))
  done
  echo "$count"
}

stop_daemon() {
  # Also clean up legacy ControlMaster socket from older script versions
  if [ -S "$LEGACY_SOCK" ]; then
    local target
    target="$(ssh_target)"
    ssh -S "$LEGACY_SOCK" -O exit "${target:-localhost}" >/dev/null 2>&1 || true
    rm -f "$LEGACY_SOCK"
  fi

  local pid
  if pid="$(daemon_pid)"; then
    kill -TERM "$pid" 2>/dev/null || true
    for _ in $(seq 1 20); do
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.15
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -KILL "$pid" 2>/dev/null || true
    fi
    rm -f "$PID_FILE"
    rm -rf "$REFS_DIR"
    echo "[tunnel] Stopped auto-reconnecting SSH tunnel daemon (pid=${pid}) on 127.0.0.1:${LOCAL_PORT}."
  else
    rm -f "$PID_FILE"
    rm -rf "$REFS_DIR"
    echo "[tunnel] No managed SSH tunnel daemon running on 127.0.0.1:${LOCAL_PORT}."
  fi
}

run_daemon() {
  local ssh_pid=""
  local sleep_pid=""
  local stopping=0

  daemon_cleanup() {
    stopping=1
    if [ -n "$ssh_pid" ] && kill -0 "$ssh_pid" 2>/dev/null; then
      kill -TERM "$ssh_pid" 2>/dev/null || true
      wait "$ssh_pid" 2>/dev/null || true
    fi
    if [ -n "$sleep_pid" ] && kill -0 "$sleep_pid" 2>/dev/null; then
      kill -TERM "$sleep_pid" 2>/dev/null || true
    fi
    rm -f "$PID_FILE"
    log_msg "Daemon stopped."
    exit 0
  }

  trap daemon_cleanup INT TERM HUP

  echo "$$" > "$PID_FILE"
  local target
  target="$(ssh_target)"
  local ssh_args=(
    -N
    -o ExitOnForwardFailure=yes
    -o ServerAliveInterval=30
    -o ServerAliveCountMax=3
    -o ConnectTimeout=10
    -o TCPKeepAlive=yes
    -p "$SSH_PORT"
    -L "127.0.0.1:${LOCAL_PORT}:${REMOTE_HOST}:${REMOTE_PORT}"
  )
  if [ -n "$SSH_KEY" ]; then
    ssh_args+=(-i "$SSH_KEY")
  fi

  log_msg "Daemon started (pid=$$): 127.0.0.1:${LOCAL_PORT} -> ${target} (${REMOTE_HOST}:${REMOTE_PORT})"

  while [ "$stopping" -eq 0 ]; do
    ssh "${ssh_args[@]}" "$target" &
    ssh_pid=$!
    set +e
    wait "$ssh_pid"
    local rc=$?
    set -e
    ssh_pid=""

    if [ "$stopping" -ne 0 ]; then
      break
    fi

    log_msg "SSH tunnel disconnected (code=${rc}); reconnecting in ${RECONNECT_DELAY}s..."
    sleep "$RECONNECT_DELAY" &
    sleep_pid=$!
    wait "$sleep_pid" 2>/dev/null || true
    sleep_pid=""
  done
}

start_daemon_and_wait() {
  if [ -z "$SSH_HOST" ]; then
    return 0
  fi

  local pid
  if pid="$(daemon_pid)"; then
    if port_listening; then
      echo "[tunnel] Reusing auto-reconnecting SSH tunnel daemon (pid=${pid}) on 127.0.0.1:${LOCAL_PORT}"
      return 0
    fi
    echo "[tunnel] Daemon (pid=${pid}) is reconnecting; waiting for 127.0.0.1:${LOCAL_PORT}..."
  else
    # Clean up legacy ControlMaster socket if present before starting watchdog daemon
    if [ -S "$LEGACY_SOCK" ]; then
      local target
      target="$(ssh_target)"
      ssh -S "$LEGACY_SOCK" -O exit "${target:-localhost}" >/dev/null 2>&1 || true
      rm -f "$LEGACY_SOCK"
    fi

    if port_listening; then
      echo "[tunnel] Reusing existing external listener on 127.0.0.1:${LOCAL_PORT}"
      return 0
    fi

    local target
    target="$(ssh_target)"
    echo "[tunnel] Starting auto-reconnecting SSH tunnel daemon: 127.0.0.1:${LOCAL_PORT} -> ${target} (${REMOTE_HOST}:${REMOTE_PORT})..."
    : > "$LOG_FILE"
    nohup "${BASH_SOURCE[0]}" _daemon </dev/null >>"$LOG_FILE" 2>&1 &
  fi

  for _ in $(seq 1 60); do
    if port_listening; then
      pid="$(daemon_pid || true)"
      echo "[tunnel] SSH tunnel ready on 127.0.0.1:${LOCAL_PORT} (daemon pid=${pid:-external}, auto-reconnect enabled)"
      return 0
    fi
    sleep 0.25
  done

  echo "[tunnel] Error: SSH tunnel did not become ready on 127.0.0.1:${LOCAL_PORT} within 15s." >&2
  if [ -f "$LOG_FILE" ]; then
    echo "[tunnel] Recent daemon log (${LOG_FILE}):" >&2
    tail -n 20 "$LOG_FILE" >&2 || true
  fi
  stop_daemon >/dev/null 2>&1 || true
  return 1
}

case "$ACTION" in
  _daemon)
    run_daemon
    ;;

  stop)
    stop_daemon
    ;;

  status)
    pid="$(daemon_pid || true)"
    refs="$(active_ref_count)"
    if [ -n "$pid" ] && port_listening; then
      echo "[tunnel] Auto-reconnecting daemon ACTIVE (pid=${pid}, refs=${refs}): 127.0.0.1:${LOCAL_PORT} -> ${SSH_HOST} (${REMOTE_HOST}:${REMOTE_PORT})"
      echo "[tunnel] Log: ${LOG_FILE}"
    elif [ -n "$pid" ]; then
      echo "[tunnel] Auto-reconnecting daemon RECONNECTING (pid=${pid}, refs=${refs}) on 127.0.0.1:${LOCAL_PORT} (log: ${LOG_FILE})"
    elif port_listening; then
      echo "[tunnel] Port 127.0.0.1:${LOCAL_PORT} is listening (external/unmanaged tunnel or local PG)."
    else
      echo "[tunnel] Not running on 127.0.0.1:${LOCAL_PORT}."
    fi
    ;;

  start)
    if [ -z "$SSH_HOST" ]; then
      exit 0
    fi
    start_daemon_and_wait
    if daemon_pid >/dev/null; then
      mkdir -p "$REFS_DIR"
      : > "$STANDALONE_MARKER"
    fi
    ;;

  run)
    shift
    if [ "${1:-}" = "--" ]; then
      shift
    fi
    if [ "$#" -eq 0 ]; then
      echo "Usage: $0 run -- <command...>" >&2
      exit 1
    fi

    if [ -z "$SSH_HOST" ]; then
      exec "$@"
    fi

    start_daemon_and_wait

    REF_FILE=""
    if daemon_pid >/dev/null; then
      mkdir -p "$REFS_DIR"
      REF_FILE="${REFS_DIR}/pid.$$"
      : > "$REF_FILE"
    fi

    CHILD_PID=""
    CLEANED=0

    cleanup_run() {
      if [ "$CLEANED" -eq 1 ]; then
        return
      fi
      CLEANED=1
      if [ -n "$CHILD_PID" ] && kill -0 "$CHILD_PID" 2>/dev/null; then
        wait "$CHILD_PID" 2>/dev/null || true
      fi
      if [ -n "$REF_FILE" ]; then
        rm -f "$REF_FILE"
        if [ "$(active_ref_count)" -eq 0 ]; then
          stop_daemon
        fi
      fi
    }

    forward_signal() {
      local sig="$1"
      if [ -n "$CHILD_PID" ] && kill -0 "$CHILD_PID" 2>/dev/null; then
        kill "-${sig}" "$CHILD_PID" 2>/dev/null || true
      fi
    }

    trap cleanup_run EXIT
    trap 'forward_signal INT' INT
    trap 'forward_signal TERM' TERM

    "$@" &
    CHILD_PID=$!
    set +e
    wait "$CHILD_PID"
    CMD_RC=$?
    # If wait was interrupted by a trapped signal, wait for child graceful exit before tearing down tunnel
    if [ -n "$CHILD_PID" ] && kill -0 "$CHILD_PID" 2>/dev/null; then
      wait "$CHILD_PID"
      CMD_RC=$?
    fi
    set -e
    exit "$CMD_RC"
    ;;

  *)
    echo "Usage: $0 {run -- <cmd...>|start|status|stop}" >&2
    exit 1
    ;;
esac
