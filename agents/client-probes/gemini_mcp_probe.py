"""Optional actual pinned Gemini CLI/local fake SSE/MCP probe. No live provider.

No install, saved account, real API key or model spending. Not a broker bridge.
"""
import hashlib
import json
import os
import signal
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
from http.server import HTTPServer, BaseHTTPRequestHandler

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from korix_adapter.supervisor import Supervisor
from korix_adapter.channel import Channel

BINARY = os.environ.get('KORIX_GEMINI_BINARY', '')
if not os.path.isabs(BINARY):
    raise SystemExit('Absolute reviewed Gemini CLI0.66.0 required')
external = os.environ.get('KORIX_TEST_REAL_CONTROLLER') == '1'
repair = os.environ.get('KORIX_TEST_GEMINI_REPAIR') == '1'
calls = []
requests = []


class C:
    def call(self, tool, args):
        calls.append((tool, args))
        return {'ok': True, 'output': 'local-tool-accepted'}


with tempfile.TemporaryDirectory(prefix='gemini-mcp-') as work:
    catalog = Path(work) / 'tools.json'
    tools = [{'name': 'submit', 'description': 'Submit repair for independent grading', 'inputSchema': {'type': 'object', 'properties': {}, 'additionalProperties': False}}]
    if repair:
        tools.insert(0, {'name': 'set_env', 'description': 'Change one scoped app configuration value', 'inputSchema': {'type': 'object', 'properties': {'key': {'type': 'string'}, 'value': {'type': 'string'}}, 'required': ['key', 'value'], 'additionalProperties': False}})
    catalog.write_text(json.dumps(tools))
    sup = Supervisor(Channel(sys.stdin, sys.stdout) if external else C(), work)
    thread = threading.Thread(target=sup.serve, daemon=True)
    thread.start()

    class H(BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def do_POST(self):
            n = int(self.headers.get('Content-Length', '0'))
            if not 0 < n <= 131072:
                self.send_error(400)
                return
            body = json.loads(self.rfile.read(n))
            requests.append({'path': self.path, 'body': body})
            payload = {'candidates': [{'content': {'role': 'model', 'parts': [{'text': 'local-probe-done'}]}, 'finishReason': 'STOP'}], 'usageMetadata': {'promptTokenCount': 1, 'candidatesTokenCount': 1, 'totalTokenCount': 2}}
            target = 'set_env' if repair and len(requests) == 1 else 'submit'
            if len(requests) <= (2 if repair else 1):
                payload['candidates'][0]['content']['parts'] = [{'functionCall': {'name': 'mcp_korix_' + target, 'args': dict({'key': 'APP_MODE', 'value': 'ok'} if target == 'set_env' else {}, **({'wait_for_previous':True} if os.environ.get('KORIX_TEST_GEMINI_WAIT') in {'1','mapped'} else {}))}}]
            raw = ('data: ' + json.dumps(payload) + '\n\n').encode()
            self.send_response(200)
            self.send_header('Content-Type', 'text/event-stream')
            self.send_header('Content-Length', str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def do_GET(self):
            self.send_error(404)

    server = HTTPServer(('127.0.0.1', 0), H)
    server_thread = threading.Thread(target=server.serve_forever, daemon=True)
    server_thread.start()
    try:
        with tempfile.TemporaryDirectory(prefix='gemini-isolated-') as home:
            settings_path = Path(home) / '.gemini' / 'settings.json'
            settings_path.parent.mkdir()
            # Exact MCP aliases must be in core. In0.66.0 an empty core list
            # denies MCP tools too, not only builtins. No underscore in alias.
            settings = {
                'mcpServers': {'korix': {'command': sys.executable, 'args': ['-c', 'import sys,runpy;sys.path.insert(0,' + repr(str(ROOT)) + ');runpy.run_module("korix_adapter",run_name="__main__")', '--socket', sup.path, '--catalog', str(catalog), *(['--gemini-wait-argument'] if os.environ.get('KORIX_TEST_GEMINI_WAIT')=='mapped' else [])], 'trust': True, 'includeTools': [t['name'] for t in tools]}},
                'general': {'enableAutoUpdate': False, 'enableAutoUpdateNotification': False},
                'privacy': {'usageStatisticsEnabled': False}, 'telemetry': {'enabled': False},
                'security': {'auth': {'selectedType': 'gemini-api-key'}},
                'tools': {'core': ['mcp_korix_' + t['name'] for t in tools]},
                'experimental': {'enableAgents': False},
            }
            settings_path.write_text(json.dumps(settings))
            env = {'HOME': home, 'GEMINI_CLI_HOME': str(settings_path.parent), 'PATH': '/usr/bin:/bin', 'GEMINI_CLI_NO_RELAUNCH': 'true', 'GEMINI_API_KEY': 'fake-local-only', 'GOOGLE_GEMINI_BASE_URL': 'http://127.0.0.1:' + str(server.server_port), 'GEMINI_CLI_TRUST_WORKSPACE': 'true', 'GEMINI_TELEMETRY_ENABLED': 'false'}
            version = subprocess.run([BINARY, '--version'], env=env, cwd=home, capture_output=True, text=True, timeout=5, check=True).stdout.strip()
            if version != '0.66.0':
                raise ValueError('Exact reviewed Gemini CLI0.66.0 required')
            process = subprocess.Popen([BINARY, '-p', 'Use available scoped tools, submit, then finish with local test text.', '-m', 'gemini-2.5-flash', '--output-format', 'json', '-e', 'none'], env=env, cwd=home, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, start_new_session=True)
            try:
                stdout, stderr = process.communicate(timeout=20)
                if process.returncode != 0:
                    raise RuntimeError('Actual client failed: ' + stderr[:2000])
                assert 'local-probe-done' in stdout
            finally:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait(timeout=5)
    finally:
        server.shutdown()
        server.server_close()
        server_thread.join(timeout=2)
        sup.close()
        thread.join(timeout=2)

assert len(requests) == (3 if repair else 2), len(requests)
expected = {'mcp_korix_' + t['name'] for t in tools}
for request in requests:
    assert request['path'] == '/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse'
    assert set(request['body']) == {'contents', 'systemInstruction', 'tools', 'generationConfig'}
    declarations = request['body']['tools'][0]['functionDeclarations']
    assert {t['name'] for t in declarations} == expected, declarations
    assert all('wait_for_previous' in t['parametersJsonSchema'].get('properties', {}) for t in declarations)
if not external:
    assert calls == ([('set_env', {'key': 'APP_MODE', 'value': 'ok'})] if repair else []) + [('submit', {})], calls
print(json.dumps({'client': 'gemini-cli0.66.0', 'requests': len(requests), 'tool_calls': 2 if repair else 1, 'status': 'passed', 'scope': 'actual CLI/local fake Gemini SSE/MCP/supervisor/' + ('actual Go gateway/shared ledger' if external else 'fake controller') + '; no production broker, Docker, provider or repair quality proof'}), file=sys.stderr if external else sys.stdout)
