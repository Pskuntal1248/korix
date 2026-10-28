"""Synthetic HTTP API using PostgreSQL via its real libpq protocol client."""
import json,os,subprocess
from http.server import BaseHTTPRequestHandler,HTTPServer
class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == '/health':
            self.send_response(200);self.end_headers();return
        if self.path != '/records':
            self.send_error(404);return
        if os.environ.get('RECORDS_MODE','ok') != 'ok':
            self.send_error(503);return
        try:
            body=subprocess.check_output([os.environ.get('TEST_PSQL','psql'),'-X','-qAt','-w','-v','ON_ERROR_STOP=1','-h',os.environ.get('DB_HOST','db'),'-U','postgres','-d','postgres','-c',"SELECT COALESCE(json_agg(r),'[]'::json) FROM (SELECT json_build_array(id,value) r FROM records ORDER BY id) t;"],timeout=3)
            body=json.dumps(json.loads(body)).encode()
        except (subprocess.SubprocessError,ValueError,OSError):
            self.send_error(502);return
        self.send_response(200);self.end_headers();self.wfile.write(body)
    def log_message(self,*_):pass
HTTPServer((os.environ.get('TEST_BIND','0.0.0.0'),int(os.environ.get('TEST_PORT','8080'))),Handler).serve_forever()
