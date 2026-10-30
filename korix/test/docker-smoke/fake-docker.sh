#!/usr/bin/env bash
# Fake `docker` used ONLY to test scripts/docker-smoke.sh control flow.
# It simulates a daemon in a state dir. It is not evidence about real Docker.
S="${FAKE_DOCKER_STATE:?}"; mkdir -p "$S"; echo "$*" >> "$S/calls"
case "$1" in
  info) [ -n "${FAKE_NO_DAEMON:-}" ] && { echo "cannot connect" >&2; exit 1; }; echo "fake-1.0";;
  build) [ -n "${FAKE_FAIL_BUILD:-}" ] && { echo "build failed" >&2; exit 1; }; touch "$S/image";;
  network) case "$2" in
    create) [ -n "${FAKE_FAIL_NETCREATE:-}" ] && { echo "network create failed" >&2; exit 1; }; touch "$S/net";;
    ls) [ -f "$S/net" ] && echo netid;;
    rm) [ -n "${FAKE_RM_FAILS:-}" ] && { echo "permission denied" >&2; exit 1; }; rm -f "$S/net";; esac;;
  image) case "$2" in
    ls) [ -f "$S/image" ] && echo imgid;;
    rm) [ -n "${FAKE_RM_FAILS:-}" ] && { echo "permission denied" >&2; exit 1; }; rm -f "$S/image";; esac;;
  run) touch "$S/container"; touch "$S/running";;
  port) echo "127.0.0.1:${FAKE_PORT:?}";;
  exec) shift; shift; if [ "$1" = kill ]; then rm -f "$S/running"; else echo ok; fi;;
  inspect) [ -f "$S/running" ] && echo true || echo false;;
  ps) [ -n "${FAKE_PS_FAILS_AFTER_RUN:-}" ] && [ -f "$S/container" ] && { echo "daemon gone" >&2; exit 1; }; [ -f "$S/container" ] && echo cid;;
  rm) [ -n "${FAKE_RM_FAILS:-}" ] && { echo "permission denied" >&2; exit 1; }; rm -f "$S/container" "$S/running";;
esac
exit 0
