#!/usr/bin/env bash
# scripts/test-failures.sh - Failure-mode tests for RestoreLab.
#
# Requires: docker, restic, go (all in PATH), Docker daemon running.
#
# This script verifies that four failure modes produce
# clear, early failures instead of silent PASS or misleading errors:
#
#   1. Corrupted archive        -> FAIL at inspect-archive
#   2. Wrong Restic password    -> FAIL at restic-metadata
#   3. Missing snapshot path    -> FAIL at restic-restore
#   4. Check exceeds timeout    -> FAIL on the check
#
# Each scenario runs `restorelab run` and inspects the JSON report.
# Exit code is 0 only if all four scenarios fail as expected.

set -euo pipefail

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

log()  { echo -e "${GREEN}[FAIL-E2E]${NC} $*"; }
warn() { echo -e "${YELLOW}[FAIL-E2E]${NC} $*"; }
fail() { echo -e "${RED}[FAIL-E2E]${NC} $*" >&2; exit 1; }

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

E2E_DIR="$ROOT/.e2e"
RESTIC_REPO="$E2E_DIR/restic-repo"
RESTIC_PASS_FILE="$E2E_DIR/restic-pass"
WRONG_PASS_FILE="$E2E_DIR/restic-pass-wrong"
FIXTURES_DIR="$E2E_DIR/fixtures"
DB_CONTAINER="restorelab-failtest-db"
TEST_DB_NAME="recovery_test_db"
TEST_DB_USER="testuser"
TEST_DB_PASS="failtest-throwaway-pass"
TEST_DB_PASSWORD="$TEST_DB_PASS"

cleanup_docker() {
    docker rm -f "$DB_CONTAINER" >/dev/null 2>&1 || true
}
trap cleanup_docker EXIT

# ---------- prerequisites ----------
log "Checking prerequisites..."
command -v docker >/dev/null || fail "docker is required"
command -v restic >/dev/null || fail "restic is required"
command -v go >/dev/null || fail "go is required"
command -v python3 >/dev/null || fail "python3 is required for JSON parsing"
docker info >/dev/null 2>&1 || fail "Docker daemon is not running"

# ---------- workspace ----------
log "Preparing fresh workspace at $E2E_DIR"
rm -rf "$E2E_DIR"
mkdir -p "$E2E_DIR" "$FIXTURES_DIR" "$RESTIC_REPO"

# ---------- image digest ----------
log "Resolving postgres:16 manifest-list digest..."
docker pull postgres:16 >/dev/null
DIGEST=$(docker image inspect postgres:16 --format '{{index .RepoDigests 0}}' \
  | sed 's/^postgres@/postgres:16@/')
[ -n "$DIGEST" ] || fail "Could not resolve postgres:16 digest"
log "  digest = $DIGEST"

# ---------- produce a valid dump once ----------
log "Producing a valid dump for reuse..."
docker run -d --name "$DB_CONTAINER" \
  -e POSTGRES_USER="$TEST_DB_USER" \
  -e POSTGRES_PASSWORD="$TEST_DB_PASS" \
  -e POSTGRES_DB="$TEST_DB_NAME" \
  postgres:16 >/dev/null

for i in $(seq 1 60); do
  if docker exec "$DB_CONTAINER" \
       pg_isready -U "$TEST_DB_USER" -d "$TEST_DB_NAME" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

docker exec -i "$DB_CONTAINER" psql -U "$TEST_DB_USER" -d "$TEST_DB_NAME" >/dev/null <<'SQL'
CREATE TABLE users (id SERIAL PRIMARY KEY, email TEXT NOT NULL);
INSERT INTO users (email) VALUES ('a@x.com'), ('b@x.com'), ('c@x.com');
SQL

docker exec "$DB_CONTAINER" \
  pg_dump -U "$TEST_DB_USER" -F c -d "$TEST_DB_NAME" -f /tmp/good.dump
docker cp "$DB_CONTAINER:/tmp/good.dump" "$FIXTURES_DIR/good.dump"
docker stop "$DB_CONTAINER" >/dev/null
docker rm "$DB_CONTAINER" >/dev/null
trap - EXIT

log "  good dump size = $(stat -c %s "$FIXTURES_DIR/good.dump") bytes"

# ---------- Restic repo with a good dump ----------
log "Initializing Restic repository..."
echo "$TEST_DB_PASS" > "$RESTIC_PASS_FILE"
chmod 600 "$RESTIC_PASS_FILE"
echo "deliberately-wrong-password" > "$WRONG_PASS_FILE"
chmod 600 "$WRONG_PASS_FILE"

export RESTIC_REPOSITORY="$RESTIC_REPO"
export RESTIC_PASSWORD_FILE="$RESTIC_PASS_FILE"
restic init >/dev/null
restic backup "$FIXTURES_DIR/good.dump" >/dev/null
log "  snapshot created"

# ---------- build restorelab ----------
log "Building restorelab..."
go build -o "$E2E_DIR/restorelab" ./cmd/restorelab

# ---------- helper: write a contract ----------
# $1 = contract path
# $2 = artifact path on host (absolute)
# $3 = repository env name (usually RESTIC_REPOSITORY)
# $4 = password env name (usually RESTIC_PASSWORD_FILE)
write_contract() {
    local path="$1" artifact="$2" repo_env="$3" pass_env="$4"
    cat > "$path" <<YAML
version: 1
name: failtest
source:
  provider: restic
  repository_env: $repo_env
  password_file_env: $pass_env
  snapshot: latest
  path: $artifact
  no_lock: false
restore:
  format: custom
test:
  engine: postgres
  image: $DIGEST
  database: recovery_test
  username: restore_test
  password_env: TEST_DB_PASSWORD
  restore_options:
    - --clean
    - --if-exists
    - --no-owner
    - --no-acl
    - --exit-on-error
  checks:
    - name: connection
      type: sql
      query: "SELECT 1"
      expect: { value: 1 }
isolation:
  network: internal
  publish_ports: false
  block_external_network: true
limits:
  max_artifact_size: 1GiB
  timeout: 5m
  memory: 1GiB
  pids: 128
  shm_size: 256MiB
cleanup:
  always: true
  remove_volumes: true
  force_remove: true
YAML
}

# ---------- helper: check report shows expected stage as FAIL ----------
# $1 = report json path
# $2 = expected failing stage name
# Exits 0 if the report's overall is FAIL and the given stage is FAIL.
check_report() {
    local report="$1" expected_stage="$2"
    python3 - "$report" "$expected_stage" <<'PY'
import json, sys
path, expected = sys.argv[1], sys.argv[2]
with open(path) as f:
    r = json.load(f)
if r.get("overall") != "FAIL":
    print(f"overall = {r.get('overall')!r}, want 'FAIL'")
    sys.exit(1)
for s in r.get("stages", []):
    if s["name"] == expected and s["status"] == "FAIL":
        sys.exit(0)
    if s["name"] == expected and s["status"] != "FAIL":
        print(f"stage {expected} status = {s['status']!r}, want 'FAIL'")
        sys.exit(1)
print(f"stage {expected} not found in report")
sys.exit(1)
PY
}

export TEST_DB_PASSWORD="$TEST_DB_PASSWORD"
export RESTIC_REPOSITORY="$RESTIC_REPO"
export RESTIC_PASSWORD_FILE="$RESTIC_PASS_FILE"

# =========================================================
# Scenario 1: Corrupted archive
# =========================================================
log ""
log "=== Scenario 1: corrupted archive ==="
cp "$FIXTURES_DIR/good.dump" "$FIXTURES_DIR/corrupt.dump"
# Overwrite 64 bytes in the middle to make it unreadable while
# keeping the file size.
python3 - "$FIXTURES_DIR/corrupt.dump" <<'PY'
import os, sys
p = sys.argv[1]
sz = os.path.getsize(p)
with open(p, 'r+b') as f:
    f.seek(sz // 2)
    f.write(b'\xde\xad\xbe\xef' * 16)
PY

# Back up the corrupt dump into a fresh repo path under the same repo.
# Restic stores paths; we use a distinct file name.
restic backup "$FIXTURES_DIR/corrupt.dump" >/dev/null

SC1_CONTRACT="$E2E_DIR/contract-corrupt.yaml"
write_contract "$SC1_CONTRACT" "$FIXTURES_DIR/corrupt.dump" RESTIC_REPOSITORY RESTIC_PASSWORD_FILE

SC1_REPORT="$E2E_DIR/report-corrupt.json"
set +e
"$E2E_DIR/restorelab" run "$SC1_CONTRACT" --json="$SC1_REPORT" >/dev/null
SC1_RC=$?
set -e
[ "$SC1_RC" -ne 0 ] || fail "scenario 1: expected nonzero exit, got $SC1_RC"
check_report "$SC1_REPORT" "inspect-archive" \
  || fail "scenario 1: report did not fail at inspect-archive"
log "  PASS: corrupted archive rejected at inspect-archive"

# =========================================================
# Scenario 2: Wrong Restic password
# =========================================================
#
# Note on expected stage:
#
# restic-metadata is intentionally best-effort: a failure there
# is recorded as WARNING so the drill can continue on older
# restic versions that lack size metadata. With a wrong password,
# the first *fatal* failure therefore occurs at restic-restore.
# The report should show:
#
#   restic-metadata  WARNING
#   restic-restore   FAIL
#   overall          FAIL
log ""
log "=== Scenario 2: wrong Restic password ==="
SC2_CONTRACT="$E2E_DIR/contract-wrongpass.yaml"
write_contract "$SC2_CONTRACT" "$FIXTURES_DIR/good.dump" RESTIC_REPOSITORY RESTIC_PASSWORD_FILE

# Temporarily point RESTIC_PASSWORD_FILE at the wrong file.
SC2_REPORT="$E2E_DIR/report-wrongpass.json"
set +e
RESTIC_PASSWORD_FILE="$WRONG_PASS_FILE" \
  "$E2E_DIR/restorelab" run "$SC2_CONTRACT" --json="$SC2_REPORT" >/dev/null
SC2_RC=$?
set -e
[ "$SC2_RC" -ne 0 ] || fail "scenario 2: expected nonzero exit, got $SC2_RC"
check_report "$SC2_REPORT" "restic-restore" \
  || fail "scenario 2: report did not fail at restic-restore"

# Extra assertion: metadata step should be WARNING, not PASS/FAIL.
python3 - "$SC2_REPORT" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    r = json.load(f)
for s in r.get("stages", []):
    if s["name"] == "restic-metadata":
        if s["status"] != "WARNING":
            print(f"restic-metadata status = {s['status']!r}, want 'WARNING'")
            sys.exit(1)
        sys.exit(0)
print("restic-metadata stage missing")
sys.exit(1)
PY
log "  PASS: wrong password -> restic-metadata WARNING, restic-restore FAIL"

# =========================================================
# Scenario 3: Missing snapshot path
# =========================================================
log ""
log "=== Scenario 3: missing snapshot path ==="
SC3_CONTRACT="$E2E_DIR/contract-missing.yaml"
MISSING_PATH="/this/path/does/not/exist/postgres.dump"
write_contract "$SC3_CONTRACT" "$MISSING_PATH" RESTIC_REPOSITORY RESTIC_PASSWORD_FILE

SC3_REPORT="$E2E_DIR/report-missing.json"
set +e
"$E2E_DIR/restorelab" run "$SC3_CONTRACT" --json="$SC3_REPORT" >/dev/null
SC3_RC=$?
set -e
[ "$SC3_RC" -ne 0 ] || fail "scenario 3: expected nonzero exit, got $SC3_RC"
check_report "$SC3_REPORT" "restic-restore" \
  || fail "scenario 3: report did not fail at restic-restore"
log "  PASS: missing path rejected at restic-restore"

# =========================================================
# Scenario 4: SQL check that exceeds the check timeout (30s)
# =========================================================
log ""
log "=== Scenario 4: check timeout ==="
# Scenario 1 left the corrupt dump as the latest snapshot.
restic backup "$FIXTURES_DIR/good.dump" >/dev/null
SC4_CONTRACT="$E2E_DIR/contract-timeout.yaml"
write_contract "$SC4_CONTRACT" "$FIXTURES_DIR/good.dump" RESTIC_REPOSITORY RESTIC_PASSWORD_FILE
sed -i 's/query: "SELECT 1"/query: "SELECT pg_sleep(40)"/' "$SC4_CONTRACT"

SC4_REPORT="$E2E_DIR/report-timeout.json"
set +e
"$E2E_DIR/restorelab" run "$SC4_CONTRACT" --json="$SC4_REPORT" >/dev/null
SC4_RC=$?
set -e
[ "$SC4_RC" -ne 0 ] || fail "scenario 4: expected nonzero exit, got $SC4_RC"
python3 - "$SC4_REPORT" <<'PY' || fail "scenario 4: report did not fail the check"
import json, sys
with open(sys.argv[1]) as f:
    r = json.load(f)
checks = r.get("checks", [])
ok = (r.get("overall") == "FAIL" and len(checks) == 1
      and checks[0]["status"] == "FAIL" and "timed out" in checks[0].get("error", ""))
if not ok:
    print(f"overall = {r.get('overall')!r}, checks = {checks}")
    sys.exit(1)
PY
log "  PASS: timed-out check reported as FAIL"

# =========================================================
# Summary
# =========================================================
log ""
log "=============================="
log "All failure-mode scenarios passed"
log "=============================="
echo "  1. corrupted archive -> inspect-archive FAIL"
echo "  2. wrong password    -> restic-restore  FAIL (metadata WARNING)"
echo "  3. missing path      -> restic-restore  FAIL"
echo "  4. check timeout     -> check           FAIL"
exit 0
