"""Synthetic configured API with a native-port SQLite-backed dependency."""
import json
import os
import socket
from http.server import BaseHTTPRequestHandler, HTTPServer

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            self.send_response(200)
            self.end_headers()
            return
        if self.path != "/records":
            self.send_error(404)
            return
        try:
            with socket.create_connection((os.environ.get("DB_HOST", "db"), int(os.environ.get("DB_PORT", "8081"))), timeout=2) as c:
                c.settimeout(2)
                c.sendall(b'{"operation":"records"}\n')
                with c.makefile("rb") as stream:
                    body = stream.readline(8193)
                if len(body) > 8192 or not body.endswith(b"\n"):
                    raise ValueError("bounded reply required")
                reply = json.loads(body)
                if set(reply) != {"records"} or not isinstance(reply["records"], list):
                    raise ValueError("records required")
                result = json.dumps(reply["records"]).encode()
        except (OSError, ValueError, TypeError):
            self.send_error(502)
            return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(result)
    def log_message(self, *_):
        pass
HTTPServer((os.environ.get("TEST_BIND", "0.0.0.0"), int(os.environ.get("TEST_PORT", "8080"))), Handler).serve_forever()
