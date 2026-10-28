"""Synthetic read-only line-JSON query protocol over TCP, not a SQL adapter."""
import json
import os
import socketserver
import sqlite3
import time

DATABASE = os.environ.get("TEST_DATABASE", "/data/records.sqlite")
class Handler(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(2)
        try:
            request = self.rfile.readline(257)
            if request != b'{"operation":"records"}\n':
                return
            mode = os.environ.get("RECORDS_MODE", "ok")
            config_path = os.environ.get("CONFIG_FILE")
            if config_path:
                with open(config_path) as f:
                    config = json.load(f)
                mode = config["RECORDS_MODE"]
            if mode != "ok":
                reply = {"error": "records unavailable"}
            else:
                work_ms = int(os.environ.get("QUERY_CPU_MS", "0"))
                if not 0 <= work_ms <= 100:
                    return
                deadline = time.process_time() + work_ms / 1000
                while time.process_time() < deadline:
                    pass
                with sqlite3.connect("file:" + DATABASE + "?mode=ro", uri=True) as c:
                    query = "select tenant,id,value from records order by tenant,id limit 101" if os.environ.get("RECORD_LAYOUT") == "tenant" else "select id,value from records order by id limit 101"
                    rows = c.execute(query).fetchall()
                reply = {"records": rows}
            self.wfile.write(json.dumps(reply).encode() + b"\n")
        except (OSError, sqlite3.Error, ValueError, KeyError):
            return
class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True
Server((os.environ.get("TEST_BIND", "0.0.0.0"), int(os.environ.get("TEST_PORT", "8081"))), Handler).serve_forever()
