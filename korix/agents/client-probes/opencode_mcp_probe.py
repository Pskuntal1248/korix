"""Optional pinned actual OpenCode probe, no install/auth/provider/Docker.
The local fake endpoint also captures the client's automatic title model call.
"""

import json, os, subprocess, threading, tempfile, sys
from http.server import HTTPServer, BaseHTTPRequestHandler
from pathlib import Path

BINARY = os.environ.get("KORIX_OPENCODE_BINARY")
if not BINARY or not os.path.isabs(BINARY):
    raise SystemExit(
        "Set KORIX_OPENCODE_BINARY to reviewed exact OpenCode 1.19.5 binary"
    )
version = subprocess.run(
    [BINARY, "--version"], capture_output=True, text=True, check=True
).stdout.strip()
if version != "1.19.5":
    raise SystemExit("OpenCode 1.19.5 required")
ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from korix_adapter.supervisor import Supervisor
from korix_adapter.channel import Channel
from korix_adapter.opencode_bridge import OpenCodeBridge

repair = os.environ.get("KORIX_TEST_OPENCODE_REPAIR") == "1"
real_bridge = os.environ.get("KORIX_TEST_OPENCODE_BRIDGE") == "1"
fixed_title = os.environ.get("KORIX_OPENCODE_FIXED_TITLE") == "1"
calls = []
requests = []


class C:
    def call(self, t, a):
        calls.append((t, a))
        return {"ok": True, "output": "submitted"}


work = tempfile.TemporaryDirectory()
catalog = work.name + "/tools.json"
open(catalog, "w").write(
    json.dumps(
        [
            {
                "name": "submit",
                "description": "Submit for independent grading",
                "inputSchema": {
                    "type": "object",
                    "properties": {},
                    "additionalProperties": False,
                },
            }
        ]
    )
)
if repair:
    tools = json.load(open(catalog))
    tools.insert(
        0,
        {
            "name": "set_env",
            "description": "Change scoped app config",
            "inputSchema": {
                "type": "object",
                "properties": {"key": {"type": "string"}, "value": {"type": "string"}},
                "required": ["key", "value"],
                "additionalProperties": False,
            },
        },
    )
    open(catalog, "w").write(json.dumps(tools))
if os.environ.get("KORIX_TEST_BRIDGE_CATALOG"):
 open(catalog,"w").write(open(os.environ["KORIX_TEST_BRIDGE_CATALOG"]).read())
external = os.environ.get("KORIX_TEST_REAL_CONTROLLER") == "1"
sup = Supervisor(Channel(sys.stdin, sys.stdout) if external else C(), work.name)
threading.Thread(target=sup.serve, daemon=True).start()


class H(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        b = self.rfile.read(int(self.headers["Content-Length"]))
        r = json.loads(b)
        requests.append({"path": self.path, "body": r})
        names = [t.get("function", {}).get("name") for t in r.get("tools", [])]
        target = next((n for n in names if n and n.endswith("submit")), None)
        delta = {"content": "opencode-local-probe"}
        finish = "stop"
        tool_count = sum(m.get("role") == "tool" for m in r.get("messages", []))
        if target and tool_count < (2 if repair else 1):
            if repair and tool_count == 0:
                target = next(n for n in names if n.endswith("set_env"))
            arguments = (
                json.dumps({"key": "APP_MODE", "value": "ok"})
                if target.endswith("set_env")
                else "{}"
            )
            delta = {
                "tool_calls": [
                    {
                        "index": 0,
                        "id": "call_probe_" + str(tool_count),
                        "type": "function",
                        "function": {"name": target, "arguments": arguments},
                    }
                ]
            }
            finish = "tool_calls"
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for d, f in [(delta, None), ({}, finish)]:
            self.wfile.write(
                (
                    "data: "
                    + json.dumps(
                        {
                            "id": "probe",
                            "object": "chat.completion.chunk",
                            "created": 1,
                            "model": "probe",
                            "choices": [{"index": 0, "delta": d, "finish_reason": f}],
                        }
                    )
                    + "\n\n"
                ).encode()
            )
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()

    def log_message(self, *a):
        pass


if real_bridge:
    bridge_catalog = json.load(open(catalog))
    s = OpenCodeBridge(sup.path, bridge_catalog, 1024).server()
else:
    s = HTTPServer(("127.0.0.1", 0), H)
threading.Thread(target=s.serve_forever, daemon=True).start()
with tempfile.TemporaryDirectory() as home:
    config = {
        "$schema": "https://opencode.ai/config.json",
        "model": "local/korix-controller" if real_bridge else "local/probe",
        "autoupdate": False,
        "share": "disabled",
        "enabled_providers": ["local"],
        "provider": {
            "local": {
                "npm": "@ai-sdk/openai-compatible",
                "name": "Local test",
                "options": {"baseURL": f"http://127.0.0.1:{s.server_port}/v1"},
                "models": {
                    ("korix-controller" if real_bridge else "probe"): {
                        "name": "probe",
                        "tool_call": True,
                        "limit": {"context": 32768, "output": 1024},
                    }
                },
            }
        },
        "tools": {"*": False, "korix_submit": True, "korix_set_env": repair},
        "permission": {
            "*": "deny",
            "korix_submit": "allow",
            "korix_set_env": "allow" if repair else "deny",
        },
        "mcp": {
            "korix": {
                "type": "local",
                "command": [
                    "/usr/bin/python3",
                    "-m",
                    "korix_adapter",
                    "--socket",
                    sup.path,
                    "--catalog",
                    catalog,
                ],
                "environment": {"PYTHONPATH": str(ROOT)},
                "enabled": True,
            }
        },
    }
    cp = home + "/config.json"
    open(cp, "w").write(json.dumps(config))
    env = {
        "HOME": home,
        "XDG_CONFIG_HOME": home + "/config",
        "XDG_DATA_HOME": home + "/data",
        "XDG_CACHE_HOME": home + "/cache",
        "PATH": "/usr/bin:/bin",
        "OPENCODE_CONFIG": cp,
        "OPENCODE_DISABLE_AUTOUPDATE": "true",
        "OPENCODE_DISABLE_MODELS_FETCH": "true",
        "OPENCODE_DISABLE_SHARE": "true",
    }
    try:
        r = subprocess.run(
            [
                BINARY,
                "run",
                *(["--title", "korix-fixed-test"] if fixed_title else []),
                "--pure",
                "--format",
                "json",
                "--model",
                "local/korix-controller" if real_bridge else "local/probe",
                "Only use korix submit, then output the local test text.",
            ],
            cwd=home,
            env=env,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=20,
        )
        result = {"returncode": r.returncode, "stdout": r.stdout, "stderr": r.stderr}
    except subprocess.TimeoutExpired as e:
        result = {"timeout": True, "stdout": str(e.stdout), "stderr": str(e.stderr)}
sup.close()
s.shutdown()
work.cleanup()
assert result.get("returncode") == 0, result
if not external:
    assert calls == [("submit", {})], calls
if not real_bridge:
    assert len(requests) == (2 if fixed_title else 3) + (1 if repair else 0), len(
        requests
    )
assert all(q["path"] == "/v1/chat/completions" for q in requests)
assert (
    "korix_submit" in result["stdout"] and '"status":"completed"' in result["stdout"]
), result
print(
    json.dumps(
        {
            "client": "opencode " + version,
            "requests": len(requests),
            "real_bridge":real_bridge,
            "automatic_title_requests": 0 if fixed_title else 1,
            "tool_calls": 2 if repair else 1,
            "status": "passed",
            "scope": "real CLI/local fake Chat SSE/MCP/supervisor/"
            + ("actual Go gateway/ledger" if external else "fake controller")
            + "; not production compatibility or model/Docker proof",
        },
        indent=2,
    ),
    file=sys.stderr if external else sys.stdout,
)
