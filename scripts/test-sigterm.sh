#!/usr/bin/env bash
# scripts/test-sigterm.sh - Verify cleanup runs on SIGTERM.
#
# Starts a recovery drill, sends SIGTERM mid-flight, then verifies
# that every Docker resource and temp directory has been removed.
#
# Requires: docker, go, restic (already checked by test-e2e.sh).
# Requires: .e2e/ workspace prepared by test-e2e.sh (the script
# runs it automatically if needed).

set -euo pipefail

GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'

log()  { echo -e "${GREEN}[SIGTERM]${NC} $*"; }
fail() { echo -e "${RED}[SIGTERM]${NC} $*" >&2; exit 1; }

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

E2E_DIR="$ROOT/.e2e"
CONTRACT="$E2E_DIR/e2e-contract.yaml"

# ---------- prepare workspace ----------
if [ ! -f "$CONTRACT" ]; then
    log "Workspace not ready. Running test-e2e.sh first..."
    ./scripts/test-e2e.sh >/dev/null 2>&1 || fail "test-e2e.sh failed"
fi
[ -f "$CONTRACT" ] || fail "contract not found: $CONTRACT"

export RESTIC_REPOSITORY="$E2E_DIR/restic-repo"
export RESTIC_PASSWORD_FILE="$E2E_DIR/restic-pass"
export TEST_DB_PASSWORD="failtest-throwaway-pass"

# ---------- baseline resource count ----------
count_resources() {
    local c v n d
    c=$(docker ps -a --filter "label=restorelab.managed=true" --format "{{.ID}}" | wc -l)
    v=$(docker volume ls --filter "label=restorelab.managed=true" --format "{{.Name}}" | wc -l)
    n=$(docker network ls --filter "label=restorelab.managed=true" --format "{{.ID}}" | wc -l)
    d=$(ls -d /tmp/restorelab-* 2>/dev/null | wc -l)
    echo "$c $v $n $d"
}

read -r BC BV BN BD <<< "$(count_resources)"
log "Baseline: containers=$BC volumes=$BV networks=$BN tempdirs=$BD"

# ---------- start a drill ----------
log "Starting restorelab run in the background..."
"$E2E_DIR/restorelab" run "$CONTRACT" >/tmp/sigterm-run.log 2>&1 &
PID=$!
log "PID=$PID. Waiting 2 seconds, then sending SIGTERM..."

sleep 2

log "Sending SIGTERM..."
kill -TERM "$PID" || true

# Wait for the process to finish (it should clean up and exit).
set +e
wait "$PID"
RC=$?
set -e
log "Process exited with code $RC"

# ---------- wait for Docker to settle ----------
sleep 3

# ---------- verify cleanup ----------
read -r AC AV AN AD <<< "$(count_resources)"

log "After:    containers=$AC volumes=$AV networks=$AN tempdirs=$AD"

EXIT=0

if [ "$AC" -ne "$BC" ]; then
    echo "  FAIL: containers leaked: was $BC, now $AC"
    docker ps -a --filter "label=restorelab.managed=true"
    EXIT=1
fi
if [ "$AV" -ne "$BV" ]; then
    echo "  FAIL: volumes leaked: was $BV, now $AV"
    docker volume ls --filter "label=restorelab.managed=true"
    EXIT=1
fi
if [ "$AN" -ne "$BN" ]; then
    echo "  FAIL: networks leaked: was $BN, now $AN"
    docker network ls --filter "label=restorelab.managed=true"
    EXIT=1
fi
if [ "$AD" -ne "$BD" ]; then
    echo "  FAIL: temp dirs leaked: was $BD, now $AD"
    ls -d /tmp/restorelab-* 2>/dev/null
    EXIT=1
fi

if [ "$EXIT" -eq 0 ]; then
    log "PASS: no resources leaked after SIGTERM"
fi

exit "$EXIT"
