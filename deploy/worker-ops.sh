#!/usr/bin/env bash
set -euo pipefail

# Standalone Worker admin helper for VPS (status, health, manual job trigger)
# (Can be invoked directly on the VPS over SSH or called by GitHub Actions workflows.)
#
# Usage:
#   ./deploy/worker-ops.sh status  [--env-file <path>]
#   ./deploy/worker-ops.sh health  [--env-file <path>]
#   ./deploy/worker-ops.sh trigger [--job <name>] [--params '<json>'] [--wait] [--timeout <sec>] [--env-file <path>]
#
# Options:
#   --job <name>        Registered job name to trigger (default: usage-sync; e.g. usage-sync, champions-season-sync)
#   --params <json>     Optional JSON object of per-run job parameters (e.g. '{"season":"M-9","formats":"double","limit":10,"dryRun":true}' or '{"scopes":"seasons","dryRun":true}')
#   --wait              Poll GET /status until the triggered run completes and fail if lastRun.success=false
#   --timeout <sec>     Max seconds to wait when --wait is set (default: 900)
#   --env-file <path>   Worker env file path (default: deploy/worker/.env)
#   -h, --help          Show this help message

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEPLOY_DIR="$ROOT_DIR/deploy"

usage() {
  sed -n '4,18p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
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
  status|health|trigger)
    ;;
  *)
    echo "[worker-ops] Error: Unknown subcommand '$CMD' (expected: status|health|trigger)" >&2
    usage >&2
    exit 1
    ;;
esac

JOB_NAME="usage-sync"
PARAMS_JSON=""
WAIT_FOR_COMPLETION=false
WAIT_TIMEOUT="900"
ENV_FILE="$DEPLOY_DIR/worker/.env"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --job|-j)
      shift
      [ "$#" -gt 0 ] || { echo "[worker-ops] Error: --job requires a value" >&2; exit 1; }
      JOB_NAME="$1"
      ;;
    --params|-p)
      shift
      [ "$#" -gt 0 ] || { echo "[worker-ops] Error: --params requires a JSON object value" >&2; exit 1; }
      PARAMS_JSON="$1"
      ;;
    --wait|-w)
      WAIT_FOR_COMPLETION=true
      ;;
    --timeout|-t)
      shift
      [ "$#" -gt 0 ] || { echo "[worker-ops] Error: --timeout requires a value" >&2; exit 1; }
      WAIT_TIMEOUT="$1"
      ;;
    --env-file|-e)
      shift
      [ "$#" -gt 0 ] || { echo "[worker-ops] Error: --env-file requires a value" >&2; exit 1; }
      ENV_FILE="$1"
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "[worker-ops] Error: Unknown argument '$1'" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

load_worker_env() {
  if [ -f "$ENV_FILE" ]; then
    unset COMPOSE_PROJECT_NAME
    set -a
    # shellcheck disable=SC1090
    source "$ENV_FILE"
    set +a
  fi
  WORKER_PORT="${WORKER_PORT:-3031}"
  WORKER_BASE_URL="http://127.0.0.1:${WORKER_PORT}"
  WORKER_TRIGGER_TOKEN="${WORKER_TRIGGER_TOKEN:-}"
}

print_json() {
  awk '{print}'
}

# Pure POSIX awk JSON extractor (zero extra tools like python3/jq required on VPS).
# Extracts state of a single job from GET /status JSON as tab-separated:
#   found\trunning\ttotalRuns\tsuccess\tduration\terror
parse_job_state() {
  local job="$1"
  awk -v target="$job" '
  function extract_bool(s, key,    re, m) {
    re = "\"" key "\":(true|false)"
    if (match(s, re)) {
      m = substr(s, RSTART, RLENGTH)
      sub("^.*:", "", m)
      return m
    }
    return "false"
  }
  function extract_int(s, key,    re, m) {
    re = "\"" key "\":[0-9]+"
    if (match(s, re)) {
      m = substr(s, RSTART, RLENGTH)
      sub("^.*:", "", m)
      return m
    }
    return "0"
  }
  function extract_str(s, key,    re, start, i, c, esc, out) {
    re = "\"" key "\":\""
    if (!match(s, re)) return ""
    start = RSTART + RLENGTH
    esc = 0
    out = ""
    for (i = start; i <= length(s); i++) {
      c = substr(s, i, 1)
      if (esc) {
        if (c == "t" || c == "n" || c == "r") out = out " "
        else out = out c
        esc = 0
      } else if (c == "\\") {
        esc = 1
      } else if (c == "\"") {
        break
      } else {
        out = out c
      }
    }
    return out
  }
  function extract_obj(s, key,    re, start, i, c, depth, in_str, esc) {
    re = "\"" key "\":\\{"
    if (!match(s, re)) return ""
    start = RSTART + RLENGTH - 1
    depth = 0; in_str = 0; esc = 0
    for (i = start; i <= length(s); i++) {
      c = substr(s, i, 1)
      if (in_str) {
        if (esc) esc = 0
        else if (c == "\\") esc = 1
        else if (c == "\"") in_str = 0
      } else {
        if (c == "\"") in_str = 1
        else if (c == "{") depth++
        else if (c == "}") {
          depth--
          if (depth == 0) return substr(s, start, i - start + 1)
        }
      }
    }
    return ""
  }
  { buf = buf $0 }
  END {
    if (!match(buf, /"jobs":\[/)) {
      print "0\tfalse\t0\tfalse\t\t"
      exit 0
    }
    pos = RSTART + RLENGTH
    len = length(buf)
    depth = 0; in_str = 0; esc = 0; obj_start = 0
    for (i = pos; i <= len; i++) {
      c = substr(buf, i, 1)
      if (in_str) {
        if (esc) esc = 0
        else if (c == "\\") esc = 1
        else if (c == "\"") in_str = 0
        continue
      }
      if (c == "\"") {
        in_str = 1
      } else if (c == "{") {
        if (depth == 0) obj_start = i
        depth++
      } else if (c == "}") {
        depth--
        if (depth == 0 && obj_start > 0) {
          obj = substr(buf, obj_start, i - obj_start + 1)
          obj_start = 0
          if (extract_str(obj, "name") == target) {
            running = extract_bool(obj, "running")
            total_runs = extract_int(obj, "totalRuns")
            lr = extract_obj(obj, "lastRun")
            success = (lr != "" ? extract_bool(lr, "success") : "false")
            duration = (lr != "" ? extract_str(lr, "duration") : "")
            err_msg = (lr != "" ? extract_str(lr, "error") : "")
            printf "1\t%s\t%s\t%s\t%s\t%s\n", running, total_runs, success, duration, err_msg
            exit 0
          }
        }
      } else if (c == "]" && depth == 0) {
        break
      }
    }
    print "0\tfalse\t0\tfalse\t\t"
  }'
}

fetch_status() {
  local curl_args=()
  if [ -n "$WORKER_TRIGGER_TOKEN" ]; then
    curl_args+=(-H "Authorization: Bearer ${WORKER_TRIGGER_TOKEN}")
  fi
  curl -fsS "${curl_args[@]}" "${WORKER_BASE_URL}/status"
}

cmd_health() {
  load_worker_env
  curl -fsS "${WORKER_BASE_URL}/healthz" | print_json
}

cmd_status() {
  load_worker_env
  fetch_status | print_json
}

cmd_trigger() {
  if ! [[ "$JOB_NAME" =~ ^[A-Za-z0-9._-]+$ ]]; then
    echo "[worker-ops] Error: Invalid --job '${JOB_NAME}' (allowed characters: A-Z, a-z, 0-9, ., _, -)." >&2
    exit 1
  fi
  if ! [[ "$WAIT_TIMEOUT" =~ ^[0-9]+$ ]] || [ "$WAIT_TIMEOUT" -lt 5 ]; then
    echo "[worker-ops] Error: --timeout must be an integer >= 5, got '${WAIT_TIMEOUT}'." >&2
    exit 1
  fi

  load_worker_env

  local prev_runs="0"
  if [ "$WAIT_FOR_COMPLETION" = true ]; then
    local pre_json pre_found pre_running _s _d _e
    pre_json="$(fetch_status)"
    IFS=$'\t' read -r pre_found pre_running prev_runs _s _d _e <<< "$(printf '%s' "$pre_json" | parse_job_state "$JOB_NAME")"
    if [ "$pre_found" != "1" ]; then
      echo "[worker-ops] Error: Job '${JOB_NAME}' is not registered in worker." >&2
      printf '%s\n' "$pre_json" | print_json >&2
      exit 1
    fi
    if [ "$pre_running" = "true" ]; then
      echo "[worker-ops] Error: Job '${JOB_NAME}' is already running." >&2
      exit 1
    fi
  fi

  local curl_args=()
  if [ -n "$WORKER_TRIGGER_TOKEN" ]; then
    curl_args+=(-H "Authorization: Bearer ${WORKER_TRIGGER_TOKEN}")
  fi
  if [ -n "$PARAMS_JSON" ]; then
    local trimmed_params
    trimmed_params="$(printf '%s' "$PARAMS_JSON" | awk '{buf = buf $0} END {gsub(/^[[:space:]]+|[[:space:]]+$/, "", buf); printf "%s", buf}')"
    if [[ "$trimmed_params" != \{*\} ]]; then
      echo "[worker-ops] Error: --params must be a JSON object (e.g. '{\"season\":\"M-9\",\"dryRun\":true}')." >&2
      exit 1
    fi
    curl_args+=(-H "Content-Type: application/json" --data "$PARAMS_JSON")
  fi

  local resp_file http_code
  resp_file="$(mktemp)"
  trap "rm -f $(printf '%q' "$resp_file")" EXIT

  http_code="$(curl -sS -o "$resp_file" -w "%{http_code}" \
    -X POST "${WORKER_BASE_URL}/trigger/${JOB_NAME}" \
    "${curl_args[@]}")"

  echo "[worker-ops] POST /trigger/${JOB_NAME} -> HTTP ${http_code}"
  print_json < "$resp_file"

  if [ "$http_code" != "202" ]; then
    echo "[worker-ops] Error: Trigger rejected (HTTP ${http_code})." >&2
    exit 1
  fi

  if [ "$WAIT_FOR_COMPLETION" != true ]; then
    echo "[worker-ops] Job '${JOB_NAME}' started asynchronously. Run './deploy/worker-ops.sh status' or 'docker logs -f pokemon-localdex-worker' to monitor."
    return 0
  fi

  echo "[worker-ops] Waiting for job '${JOB_NAME}' to finish (timeout=${WAIT_TIMEOUT}s)..."
  local started_at now elapsed status_json found running total_runs success duration err_msg
  started_at="$(date +%s)"
  while true; do
    sleep 5
    status_json="$(fetch_status)"
    IFS=$'\t' read -r found running total_runs success duration err_msg <<< "$(printf '%s' "$status_json" | parse_job_state "$JOB_NAME")"

    now="$(date +%s)"
    elapsed=$((now - started_at))

    if [ "$running" = "false" ] && [ "$total_runs" -gt "$prev_runs" ]; then
      echo "=== JOB COMPLETED (${JOB_NAME}) ==="
      printf '%s\n' "$status_json" | print_json
      if [ "$success" != "true" ]; then
        echo "[worker-ops] Error: Job '${JOB_NAME}' failed after ${duration}: ${err_msg}" >&2
        exit 1
      fi
      echo "[worker-ops] Job '${JOB_NAME}' succeeded in ${duration}."
      return 0
    fi

    if [ "$elapsed" -ge "$WAIT_TIMEOUT" ]; then
      echo "[worker-ops] Error: Timed out after ${elapsed}s waiting for job '${JOB_NAME}' (job continues running in background)." >&2
      printf '%s\n' "$status_json" | print_json >&2
      exit 1
    fi
    echo "[worker-ops] Still running '${JOB_NAME}' (${elapsed}s elapsed)..."
  done
}

case "$CMD" in
  health)  cmd_health ;;
  status)  cmd_status ;;
  trigger) cmd_trigger ;;
esac
