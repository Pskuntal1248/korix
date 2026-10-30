#!/usr/bin/env bash
# Tests scripts/docker-smoke.sh control flow against a FAKE docker. This is not
# evidence that real Docker works; it checks the script's PASS/FAIL logic, exit
# codes and label-scoped cleanup.
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
T="$(mktemp -d)"; trap 'kill $SRV 2>/dev/null; rm -rf "$T"' EXIT
mkdir -p "$T/bin"; cp "$ROOT/test/docker-smoke/fake-docker.sh" "$T/bin/docker"; chmod +x "$T/bin/docker"
export FAKE_DOCKER_STATE="$T/state" PATH="$T/bin:$PATH"; mkdir -p "$T/state"
PORT="${FAKE_PORT:-18765}"; export FAKE_PORT="$PORT"
python3 - "$PORT" "$T/state" <<'PY' &
import sys, os
from http.server import BaseHTTPRequestHandler, HTTPServer
port, state = int(sys.argv[1]), sys.argv[2]
class H(BaseHTTPRequestHandler):
    def do_GET(self):
        if os.path.exists(state + "/running"):
            self.send_response(200); self.end_headers(); self.wfile.write(b"ok\n")
        else:
            self.send_response(503); self.end_headers()
    def log_message(self, *a): pass
HTTPServer(("127.0.0.1", port), H).serve_forever()
PY
SRV=$!; sleep 1
ok=0
out="$(KORIX_SMOKE_RUN_ID=smoke-test-0001 bash "$ROOT/scripts/docker-smoke.sh" 2>&1)"; rc=$?
echo "$out" | tail -4
[ $rc -eq 0 ] && echo "$out" | grep -q "cleanup left 0 labeled" || { echo "TEST FAIL: happy path rc=$rc"; ok=1; }
# every list/remove must be scoped to the run label, and no prune is used
if grep -E "prune" "$T/state/calls"; then echo "TEST FAIL: prune used"; ok=1; fi
if grep -E "^(ps|network ls|image ls)" "$T/state/calls" | grep -v "label=korix.run=smoke-test-0001"; then echo "TEST FAIL: unscoped listing"; ok=1; fi
if grep -E -- "--privileged|--network host|-v " "$T/state/calls"; then echo "TEST FAIL: unsafe flag"; ok=1; fi
# no daemon: exit 2, nothing created
rm -rf "$T/state"; mkdir -p "$T/state"
out="$(FAKE_NO_DAEMON=1 KORIX_SMOKE_RUN_ID=smoke-test-0002 bash "$ROOT/scripts/docker-smoke.sh" 2>&1)"; rc=$?
[ $rc -eq 2 ] && ! grep -qE "^(build|run|network create)" "$T/state/calls" || { echo "TEST FAIL: no-daemon rc=$rc"; ok=1; }
# invalid run id: refuse, create nothing
rm -rf "$T/state"; mkdir -p "$T/state"
for bad in 'a b' 'x*' 'ab' 'UPPER-CASE-id' 'dot.dot.dot'; do
  KORIX_SMOKE_RUN_ID="$bad" bash "$ROOT/scripts/docker-smoke.sh" >/dev/null 2>&1; rc=$?
  [ $rc -eq 2 ] || { echo "TEST FAIL: bad run id '$bad' rc=$rc"; ok=1; }
done
grep -qE "^(build|run|network create|rm)" "$T/state/calls" 2>/dev/null && { echo "TEST FAIL: bad id created/removed something"; ok=1; }
# Failure paths. Each uses its own state dir. The original failure must stay
# visible and the exit code non-zero, and cleanup problems must be reported.
runcase() { # runcase <name> <id> VAR=1...  -> sets out, rc
  rm -rf "$T/state"; mkdir -p "$T/state"; local id="$2"; shift 2
  out="$(env "$@" KORIX_SMOKE_RUN_ID="$id" bash "$ROOT/scripts/docker-smoke.sh" 2>&1)"; rc=$?
}
runcase build smoke-case-build FAKE_FAIL_BUILD=1
{ [ $rc -eq 1 ] && echo "$out" | grep -q "FAIL  build fixture image" && echo "$out" | grep -q "cleanup left 0"; } || { echo "TEST FAIL: early build failure rc=$rc"; ok=1; }
runcase netfail smoke-case-net FAKE_FAIL_NETCREATE=1 FAKE_RM_FAILS=1
{ [ $rc -eq 1 ] && echo "$out" | grep -q "FAIL  create labeled network" && echo "$out" | grep -q "WARN  cleanup: remove image" && echo "$out" | grep -q "FAIL  cleanup left 1 labeled"; } || { echo "TEST FAIL: early failure + failed cleanup rc=$rc"; echo "$out"; ok=1; }
runcase rmfail smoke-case-rm FAKE_RM_FAILS=1
{ [ $rc -eq 1 ] && echo "$out" | grep -q "FAIL  cleanup left" && echo "$out" | grep -q "RESULT: FAIL"; } || { echo "TEST FAIL: otherwise-green run with leftovers must fail rc=$rc"; ok=1; }
runcase listfail smoke-case-list FAKE_PS_FAILS_AFTER_RUN=1
{ [ $rc -eq 1 ] && echo "$out" | grep -q "WARN  cleanup:" && echo "$out" | grep -q "left unknown"; } || { echo "TEST FAIL: unlistable cleanup must be unknown+fail rc=$rc"; ok=1; }
[ $ok -eq 0 ] && echo "docker-smoke script logic: OK (fake docker; not real Docker evidence)"
exit $ok
