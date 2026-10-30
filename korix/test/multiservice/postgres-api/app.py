"""Synthetic HTTP API using PostgreSQL via its real libpq protocol client."""
import json,os,subprocess
from http.server import BaseHTTPRequestHandler,HTTPServer
class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path!='/synthetic-write' or os.environ.get('ACK_WRITES')!='enabled' or os.environ.get('TEST_WRITE_BROKEN')=='enabled':
            self.send_error(404);return
        try:
            n=int(self.headers.get('Content-Length','0'))
            if not 0<n<=32768:raise ValueError('size')
            record=json.loads(self.rfile.read(n))
            if set(record)!={'table','row'} or record['table']!='records' or not isinstance(record['row'],list) or len(record['row'])!=2 or type(record['row'][0]) is not int or not -(2**53)<record['row'][0]<2**53 or type(record['row'][1]) is not str or '\x00' in record['row'][1]:raise ValueError('record')
            value=('wrong' if os.environ.get('TEST_WRONG_WRITE')=='enabled' else record['row'][1]).replace("'","''")
            sql="BEGIN; SET LOCAL standard_conforming_strings=on; SET LOCAL synchronous_commit=on; INSERT INTO records(id,value) VALUES ("+str(record['row'][0])+",'"+value+"'); COMMIT;"
            if os.environ.get('TEST_FALSE_ACK')!='enabled':
                subprocess.check_output([os.environ.get('TEST_PSQL','psql'),'-X','-qAt','-w','-v','ON_ERROR_STOP=1','-h',os.environ.get('DB_HOST','db'),'-U','postgres','-d','postgres','-c',sql],timeout=3)
        except (ValueError,TypeError,KeyError,subprocess.SubprocessError,OSError):
            self.send_error(502);return
        self.send_response(201);self.end_headers();self.wfile.write(json.dumps({'accepted':True,'record':record}).encode())
    def do_GET(self):
        if self.path == '/health':
            self.send_response(200);self.end_headers();return
        if self.path != '/records':
            self.send_error(404);return
        if os.environ.get('RECORDS_MODE','ok') != 'ok':
            self.send_error(503);return
        try:
            body=subprocess.check_output([os.environ.get('TEST_PSQL','psql'),'-X','-qAt','-w','-v','ON_ERROR_STOP=1','-h',os.environ.get('DB_HOST','db'),'-U','postgres','-d','postgres','-c',"BEGIN READ ONLY; SET LOCAL lock_timeout='200ms'; SELECT COALESCE(json_agg(r),'[]'::json) FROM (SELECT json_build_array(id,value) r FROM records ORDER BY id) t; COMMIT;"],timeout=3)
            body=json.dumps(json.loads(body)).encode()
        except (subprocess.SubprocessError,ValueError,OSError):
            self.send_error(502);return
        self.send_response(200);self.end_headers();self.wfile.write(body)
    def log_message(self,*_):pass
HTTPServer((os.environ.get('TEST_BIND','0.0.0.0'),int(os.environ.get('TEST_PORT','8080'))),Handler).serve_forever()
