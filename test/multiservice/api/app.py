"""Synthetic test API; deliberate env fault affects behavior, not DB records."""
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.request import urlopen

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            self.send_response(200)
            self.end_headers()
            return
        if self.path not in ("/records", "/preserved"):
            self.send_error(404)
            return
        if self.path == "/records" and os.environ.get("APP_MODE", "ok") != "ok":
            self.send_error(503)
            return
        try:
            with urlopen("http://db:8081/records", timeout=2) as r:
                body = r.read(8192)
        except Exception:
            self.send_error(502)
            return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)
    def log_message(self, *_):
        pass

HTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
