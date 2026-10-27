#!/usr/bin/env python3
"""Actual authored relay + local HTTP socket close/rebind, NOT Docker evidence."""
import http.server
import pathlib
import socket
import subprocess
import threading
import time
import urllib.error
import urllib.request

root = pathlib.Path(__file__).resolve().parent.parent
source = (root / "internal/graphbackend/relay.go").read_text()
script = source.split("const relayScript = `", 1)[1].split("`", 1)[0]
class Server(http.server.HTTPServer):
    allow_reuse_address = True
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"seed-v1")
    def log_message(self, *_):
        pass
up = Server(("127.0.0.1", 0), Handler)
port = up.server_port
threading.Thread(target=up.serve_forever, daemon=True).start()
# The relay has its intentionally fixed9000 listener; fail if occupied, no kills.
probe = socket.socket()
probe.bind(("127.0.0.1", 9000))
probe.close()
p = subprocess.Popen(["python3", "-c", script, "127.0.0.1", str(port)], stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
try:
    def wait_ready():
        deadline = time.monotonic() + 3
        while True:
            try:
                with urllib.request.urlopen("http://127.0.0.1:9000/health", timeout=.2) as r:
                    if r.status == 200:
                        return
            except (OSError, urllib.error.URLError):
                pass
            if time.monotonic() > deadline:
                raise AssertionError("declared readiness never returned")
            time.sleep(.01)
    wait_ready()
    for _ in range(3):
        up.shutdown()
        up.server_close()
        # Reproduce absence of listener after process state says 'running'.
        def restart():
            global up
            time.sleep(.15)
            up = Server(("127.0.0.1", port), Handler)
            threading.Thread(target=up.serve_forever, daemon=True).start()
        thread = threading.Thread(target=restart)
        thread.start()
        wait_ready()
        thread.join()
        with urllib.request.urlopen("http://127.0.0.1:9000/preserved", timeout=1) as r:
            assert r.read() == b"seed-v1"
    print("PASS actual relay HTTP after3delayed upstream socket recreations (not Docker)")
finally:
    p.terminate()
    p.wait(timeout=3)
    up.shutdown()
    up.server_close()
