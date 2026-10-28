"""Synthetic read-only line-JSON query protocol over TCP, not a SQL adapter."""
import json
import os
import socketserver
import sqlite3

DATABASE = os.environ.get("TEST_DATABASE", "/data/records.sqlite")
class Handler(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(2)
        try:
            request = self.rfile.readline(257)
            if request != b'{"operation":"records"}\n':
                return
            if os.environ.get("RECORDS_MODE", "ok") != "ok":
                reply = {"error": "records unavailable"}
            else:
                with sqlite3.connect("file:" + DATABASE + "?mode=ro", uri=True) as c:
                    rows = c.execute("select id,value from records order by id limit 101").fetchall()
                reply = {"records": rows}
            self.wfile.write(json.dumps(reply).encode() + b"\n")
        except (OSError, sqlite3.Error):
            return
class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True
Server((os.environ.get("TEST_BIND", "0.0.0.0"), int(os.environ.get("TEST_PORT", "8081"))), Handler).serve_forever()
