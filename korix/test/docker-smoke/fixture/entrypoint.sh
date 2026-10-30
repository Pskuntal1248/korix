#!/bin/sh
# PID 1 entrypoint for the synthetic fixture. BusyBox httpd does not install
# a SIGTERM handler when run directly as PID 1, so the process_kill fault
# (docker exec <container> kill 1) has nothing to act on it. This trap
# forwards TERM to the httpd child so the fault takes effect.
set -e

httpd -f -p 8080 -h /www &
child=$!

term() {
	kill -TERM "$child" 2>/dev/null
}
trap term TERM INT

wait "$child"
