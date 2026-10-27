#!/bin/sh
# APP_MODE:
#   ok (default)  serve /www, so GET / returns 200
#   broken        keep running but serve an empty root, so GET / returns 404
set -e
case "${APP_MODE:-ok}" in
ok) root=/www ;;
broken) root=/empty ;;
*)
	echo "app: unknown APP_MODE" >&2
	exit 4
	;;
esac
httpd -f -p 8080 -h "$root" &
child=$!
trap 'kill -TERM "$child" 2>/dev/null' TERM INT
wait "$child"
