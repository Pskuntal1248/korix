"""Synthetic durable SQLite database service with HTTP test protocol, not Postgres."""
import json
import os
import sqlite3
from http.server import BaseHTTPRequestHandler, HTTPServer

DB = "/data/records.sqlite"
with sqlite3.connect(DB) as c:
    c.execute("create table if not exists records(id integer primary key, value text)")
    c.execute("insert or ignore into records values(1, 'seed-v1')")

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path not in ("/health", "/records"):
            self.send_error(404)
            return
        if self.path == "/records" and os.environ.get("RECORDS_MODE", "ok") != "ok":
            self.send_error(503)
            return
        with sqlite3.connect(DB) as c:
            rows = c.execute("select id,value from records order by id").fetchall()
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(rows).encode())
    def log_message(self, *_):
        pass

HTTPServer(("0.0.0.0", 8081), Handler).serve_forever()
