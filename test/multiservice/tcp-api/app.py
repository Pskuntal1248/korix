"""Synthetic configured API with a native-port SQLite-backed dependency."""
import json
import os
import socket
from http.server import BaseHTTPRequestHandler, HTTPServer

class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/synthetic-write" or os.environ.get("ACK_WRITES") != "enabled":
            self.send_error(404)
            return
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 32768:
                raise ValueError("size")
            record = json.loads(self.rfile.read(size))
            if set(record) != {"table", "row"} or record["table"] != "records" or not isinstance(record["row"],list) or len(record["row"])!=2 or type(record["row"][0]) is not int or type(record["row"][1]) is not str:
                raise ValueError("record")
            request = json.dumps({"operation":"create", "record":record}).encode()+b"\n"
            with socket.create_connection((os.environ.get("DB_HOST","db"),int(os.environ.get("DB_PORT","8081"))),timeout=2) as c:
                c.settimeout(2);c.sendall(request)
                with c.makefile("rb") as stream:
                    raw=stream.readline(65537)
                if len(raw)>65536 or not raw.endswith(b"\n"):
                    raise ValueError("reply")
                reply=json.loads(raw)
                if reply!={"accepted":True,"record":record}:
                    raise ValueError("not accepted")
        except (OSError,ValueError,TypeError,KeyError):
            self.send_error(502)
            return
        self.send_response(201);self.end_headers();self.wfile.write(json.dumps(reply).encode())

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
