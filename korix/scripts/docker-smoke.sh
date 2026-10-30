#!/usr/bin/env bash
# Docker capability smoke. NOT a Korix backend test: `korix run` does not exist
# yet. This only checks that the host's Docker can do the things a Korix
# backend will need: build, run with labels, publish on loopback, exec inside a
# container, observe a killed process, and clean up ONLY what this run created.
#
# Prerequisites: a running Docker daemon, `docker` on PATH, `curl`. Needs
# network access to pull busybox:1.36 (about 4 MB) unless it is already local.
# It never uses --privileged, host networking, host mounts, or prune. Every
# resource carries label korix.run=<unique id>; cleanup filters on that label.
set -u

RUN_ID="${KORIX_SMOKE_RUN_ID:-smoke-$(date +%s)-$$}"
# Same shape the Go side enforces (a-z0-9 and -, 8-63 chars); an odd id must never widen the label filter.
case "${RUN_ID}" in
  *[!a-z0-9-]*|""|-*) echo "invalid KORIX_SMOKE_RUN_ID; nothing was created."; exit 2;;
esac
[ "${#RUN_ID}" -ge 8 ] && [ "${#RUN_ID}" -le 63 ] || { echo "invalid KORIX_SMOKE_RUN_ID length; nothing was created."; exit 2; }
DIR="$(cd "$(dirname "$0")/.." && pwd)/test/docker-smoke/fixture"
IMAGE="korix-smoke:${RUN_ID}"
NAME="korix-smoke-${RUN_ID}"
NET="korix-smoke-net-${RUN_ID}"
LABEL="korix.run=${RUN_ID}"
fail=0

step() { # step <name> <command...>
  local name="$1"; shift
  if out="$("$@" 2>&1)"; then echo "PASS  ${name}"; return 0; fi
  echo "FAIL  ${name}"; echo "$out" | sed 's/^/        /' | head -15; fail=1; return 1
}

# Removal errors are shown, never swallowed. Listing failures count as
# "unknown", which fails the run: absence of output is not proof of cleanup.
armed=0; torn=0; leftover_msg=""
list_ids() { # list_ids <docker args...>; sets IDS, returns non-zero if docker failed
  IDS="$("$@" 2>&1)" || { echo "WARN  cleanup: '$*' failed: $(echo "$IDS" | head -3)" >&2; return 1; }
}
remove_labeled() {
  local id kind
  for kind in container network image; do
    case "${kind}" in
      container) list_ids docker ps -aq --no-trunc --filter "label=${LABEL}" ;;
      network)   list_ids docker network ls -q --no-trunc --filter "label=${LABEL}" ;;
      image)     list_ids docker image ls -q --no-trunc --filter "label=${LABEL}" ;;
    esac || { leftover_msg="could not list ${kind}s"; continue; }
    for id in ${IDS}; do
      case "${kind}" in
        container) o="$(docker rm -f "${id}" 2>&1)" ;;
        network)   o="$(docker network rm "${id}" 2>&1)" ;;
        image)     o="$(docker image rm -f "${id}" 2>&1)" ;;
      esac || echo "WARN  cleanup: remove ${kind} ${id} failed: $(echo "$o" | head -3)"
    done
  done
}
count_leftovers() { # prints a number, or "unknown" when docker could not be asked
  local n=0 c
  for c in "docker ps -aq --no-trunc" "docker network ls -q --no-trunc" "docker image ls -q --no-trunc"; do
    list_ids ${c} --filter "label=${LABEL}" || { echo unknown; return; }
    n=$((n + $(echo "${IDS}" | grep -c .)))
  done
  echo "${n}"
}
teardown() { # idempotent; only acts once docker is known reachable
  [ "${armed}" = "1" ] && [ "${torn}" = "0" ] || return 0
  torn=1
  remove_labeled
  local left; left="$(count_leftovers)"
  if [ "${left}" = "0" ]; then echo "PASS  cleanup left 0 labeled resources"
  else echo "FAIL  cleanup left ${left} labeled resources (run id ${RUN_ID}; remove by label ${LABEL})"; fail=1; fi
}
# On any exit path: clean up, verify, and keep the original failure code. A
# clean exit with leftovers becomes a failure.
on_exit() {
  local rc=$?
  teardown
  if [ "${rc}" -eq 0 ] && [ "${fail}" -ne 0 ]; then rc=1; fi
  exit "${rc}"
}
trap on_exit EXIT

echo "run id: ${RUN_ID}"
step "docker daemon reachable" docker info --format '{{.ServerVersion}}' || { echo "Docker is not available; nothing was created."; exit 2; }
armed=1

step "build fixture image" docker build --label "${LABEL}" --label korix.managed=true -t "${IMAGE}" "${DIR}" || exit 1
step "create labeled network" docker network create --label "${LABEL}" --label korix.managed=true "${NET}" || exit 1
step "run labeled container (loopback port, 64m, read-only)" \
  docker run -d --name "${NAME}" --label "${LABEL}" --label korix.managed=true --label korix.role=app \
    --network "${NET}" -p 127.0.0.1::8080 --memory 64m --read-only "${IMAGE}" || exit 1

# busybox:1.36 is a mutable tag: record the digest actually used.
echo "INFO  base image digest: $(docker image inspect --format '{{index .RepoDigests 0}}' busybox:1.36 2>/dev/null || echo 'unknown (not recorded by docker)')"
ADDR="$(docker port "${NAME}" 8080/tcp 2>/dev/null | grep '^127\.0\.0\.1:' | head -1)"
[ -n "${ADDR}" ] && echo "PASS  loopback port mapped (${ADDR})" || { echo "FAIL  loopback port mapped"; fail=1; }

healthy() { curl -fsS --max-time 2 "http://${ADDR}/" 2>/dev/null | grep -qx ok; }
for _ in $(seq 1 20); do healthy && break; sleep 0.5; done
step "HTTP health reachable from the host" healthy

step "exec inside the container" sh -c "docker exec ${NAME} wget -qO- http://127.0.0.1:8080/ | grep -qx ok"

# Fault: stop the server process (PID 1 in this container).
docker exec "${NAME}" kill 1 >/dev/null 2>&1
sleep 1
state="$(docker inspect -f '{{.State.Running}}' "${NAME}" 2>/dev/null)"
[ "${state}" = "false" ] && echo "PASS  process kill observed (container stopped)" || { echo "FAIL  process kill observed (running=${state})"; fail=1; }
step "health fails after the fault" sh -c "! curl -fsS --max-time 2 http://${ADDR}/ >/dev/null 2>&1"

# Teardown must leave nothing with this run's label (also runs from the EXIT trap).
teardown

if [ "${fail}" = "0" ]; then echo "RESULT: PASS (Docker capability only; this is not a Korix backend test)"; else echo "RESULT: FAIL"; fi
exit "${fail}"
