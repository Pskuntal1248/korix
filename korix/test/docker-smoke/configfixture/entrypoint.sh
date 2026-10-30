#!/bin/sh
# KORIX_FIXTURE_MODE:
#   ok (default)  serve /www, so GET / returns 200
#   broken        keep running but serve an empty root, so GET / returns 404
#   exit          refuse to start (exit 3): the app is stopped
set -e

case "${KORIX_FIXTURE_MODE:-ok}" in
ok) root=/www ;;
broken) root=/empty ;;
exit)
	echo "fixture: KORIX_FIXTURE_MODE=exit, not starting" >&2
	exit 3
	;;
*)
	echo "fixture: unknown KORIX_FIXTURE_MODE" >&2
	exit 4
	;;
esac

httpd -f -p 8080 -h "$root" &
child=$!
trap 'kill -TERM "$child" 2>/dev/null' TERM INT
wait "$child"
