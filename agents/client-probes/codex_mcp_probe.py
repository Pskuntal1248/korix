"""Optional pinned real Codex/MCP probe. Fake local Responses endpoint and fake
controller only: no credentials, provider, Docker, repair grading or spend.
Run with KORIX_CODEX_BINARY=/absolute/path/to/codex. No automatic install.
"""

import json, os, subprocess, threading, tempfile
from http.server import HTTPServer, BaseHTTPRequestHandler

requests = []
from pathlib import Path

BINARY = os.environ.get("KORIX_CODEX_BINARY")
if not BINARY or not os.path.isabs(BINARY):
    raise SystemExit("Set KORIX_CODEX_BINARY to the pinned codex 0.166.0 executable")
version = subprocess.run(
    [BINARY, "--version"], capture_output=True, text=True, check=True
).stdout.strip()
if version != "codex-cli 0.166.0":
    raise SystemExit("Pinned codex-cli 0.166.0 required")
ROOT = Path(__file__).resolve().parents[1]
import sys, io

sys.path.insert(0, str(ROOT))
from korix_adapter.supervisor import Supervisor
from korix_adapter.channel import Channel

calls = []


class C:
    def call(self, tool, args):
        calls.append({"tool": tool, "args": args})
        return {"ok": True, "output": "controller-submit-accepted"}


work = tempfile.TemporaryDirectory(prefix="codex-mcp-")
repair = os.environ.get("KORIX_TEST_CODEX_REPAIR") == "1"
catalog = os.path.join(work.name, "tools.json")
open(catalog, "w").write(
    json.dumps(
        [
            {
                "name": "submit",
                "description": "Submit repair for independent grading",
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
            "description": "Change one scoped app configuration value",
            "inputSchema": {
                "type": "object",
                "properties": {"key": {"type": "string"}, "value": {"type": "string"}},
                "required": ["key", "value"],
                "additionalProperties": False,
            },
        },
    )
    open(catalog, "w").write(json.dumps(tools))
external = os.environ.get("KORIX_TEST_REAL_CONTROLLER") == "1"
controller = Channel(sys.stdin, sys.stdout) if external else C()
supervisor = Supervisor(controller, work.name)
threading.Thread(target=supervisor.serve, daemon=True).start()


class H(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        n = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(n)
        requests.append(
            {
                "path": self.path,
                "headers": {
                    k: v
                    for k, v in self.headers.items()
                    if k.lower() not in ["authorization"]
                },
                "body": json.loads(body),
            }
        )
        events = [
            {
                "type": "response.created",
                "response": {
                    "id": "probe",
                    "object": "response",
                    "status": "in_progress",
                    "output": [],
                },
            },
            {
                "type": "response.output_item.added",
                "output_index": 0,
                "item": {
                    "id": "msg_probe",
                    "type": "message",
                    "role": "assistant",
                    "content": [],
                },
            },
            {
                "type": "response.content_part.added",
                "item_id": "msg_probe",
                "output_index": 0,
                "content_index": 0,
                "part": {"type": "output_text", "text": ""},
            },
            {
                "type": "response.output_text.delta",
                "item_id": "msg_probe",
                "output_index": 0,
                "content_index": 0,
                "delta": "korix-real-codex-probe",
            },
            {
                "type": "response.output_text.done",
                "item_id": "msg_probe",
                "output_index": 0,
                "content_index": 0,
                "text": "korix-real-codex-probe",
            },
            {
                "type": "response.output_item.done",
                "output_index": 0,
                "item": {
                    "id": "msg_probe",
                    "type": "message",
                    "status": "completed",
                    "role": "assistant",
                    "content": [
                        {
                            "type": "output_text",
                            "text": "korix-real-codex-probe",
                            "annotations": [],
                        }
                    ],
                },
            },
            {
                "type": "response.completed",
                "response": {
                    "id": "probe",
                    "object": "response",
                    "status": "completed",
                    "output": [
                        {
                            "id": "msg_probe",
                            "type": "message",
                            "status": "completed",
                            "role": "assistant",
                            "content": [
                                {
                                    "type": "output_text",
                                    "text": "korix-real-codex-probe",
                                    "annotations": [],
                                }
                            ],
                        }
                    ],
                    "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
                },
            },
        ]
        names = [t.get("name", "") for t in requests[-1]["body"].get("tools", [])]
        target = (
            "submit"
            if any(
                t.get("type") == "namespace" and t.get("name") == "mcp__korix"
                for t in requests[-1]["body"].get("tools", [])
            )
            else None
        )
        if (len(requests) == 1 or (repair and len(requests) == 2)) and target:
            target = "set_env" if repair and len(requests) == 1 else "submit"
            arguments = (
                json.dumps({"key": "APP_MODE", "value": "ok"})
                if target == "set_env"
                else "{}"
            )
            item = {
                "id": "fc_probe",
                "type": "function_call",
                "call_id": "call_probe_" + str(len(requests)),
                "name": target,
                "namespace": "mcp__korix",
                "arguments": arguments,
                "status": "completed",
            }
            events = [
                {
                    "type": "response.created",
                    "response": {"id": "probe", "status": "in_progress", "output": []},
                },
                {
                    "type": "response.output_item.added",
                    "output_index": 0,
                    "item": dict(item, arguments=""),
                },
                {
                    "type": "response.function_call_arguments.delta",
                    "output_index": 0,
                    "item_id": "fc_probe",
                    "delta": arguments,
                },
                {
                    "type": "response.function_call_arguments.done",
                    "output_index": 0,
                    "item_id": "fc_probe",
                    "arguments": arguments,
                },
                {"type": "response.output_item.done", "output_index": 0, "item": item},
                {
                    "type": "response.completed",
                    "response": {
                        "id": "probe",
                        "status": "completed",
                        "output": [item],
                        "usage": {
                            "input_tokens": 1,
                            "output_tokens": 1,
                            "total_tokens": 2,
                        },
                    },
                },
            ]
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for e in events:
            self.wfile.write(
                ("event: " + e["type"] + "\ndata: " + json.dumps(e) + "\n\n").encode()
            )
            self.wfile.flush()

    def log_message(self, *a):
        pass


s = HTTPServer(("127.0.0.1", 0), H)
threading.Thread(target=s.serve_forever, daemon=True).start()
with tempfile.TemporaryDirectory(prefix="codex-isolated-") as home:
    env = {"HOME": home, "CODEX_HOME": home, "PATH": "/usr/bin:/bin", "NO_COLOR": "1"}
    open(os.path.join(home, "config.toml"), "w").write(
        f'features.goals=false\nfeatures.view_image=false\nfeatures.default_mode_request_user_input=false\n[mcp_servers.korix]\ncommand="/usr/bin/python3"\nargs='
        + json.dumps(
            ["-m", "korix_adapter", "--socket", supervisor.path, "--catalog", catalog]
        )
        + f'\nrequired=true\ndefault_tools_approval_mode="approve"\n[mcp_servers.korix.env]\nPYTHONPATH={json.dumps(str(ROOT))}\n'
    )
    args = [
        BINARY,
        "exec",
        "--skip-git-repo-check",
        "--ephemeral",
        "--sandbox",
        "read-only",
        "--json",
        "-m",
        "korix-probe",
        "-c",
        'model_provider="korix"',
        "-c",
        'model_providers.korix.name="Korix local nonpaid probe"',
        "-c",
        f'model_providers.korix.base_url="http://127.0.0.1:{s.server_port}/v1"',
        "-c",
        'model_providers.korix.wire_api="responses"',
        "-c",
        "model_providers.korix.requires_openai_auth=false",
        "-c",
        'web_search="disabled"',
        "-c",
        "features.multi_agent=false",
        "-c",
        "features.shell_tool=false",
        "--disable",
        "apps",
        "--disable",
        "plugins",
        "Use only the supplied Korix MCP submit tool, then output the fixed local probe response.",
    ]
    try:
        r = subprocess.run(
            args,
            env=env,
            cwd=home,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=30,
        )
        result = {
            "returncode": r.returncode,
            "stdout": r.stdout,
            "stderr": r.stderr,
            "requests": requests,
        }
    except subprocess.TimeoutExpired as e:
        result = {
            "timeout": True,
            "stdout": str(e.stdout),
            "stderr": str(e.stderr),
            "requests": requests,
        }
supervisor.close()
work.cleanup()
s.shutdown()
assert result.get("returncode") == 0, result
if not external:
    assert calls == [{"tool": "submit", "args": {}}], calls
assert len(requests) == (3 if repair else 2), len(requests)
assert all(q["path"] == "/v1/responses" for q in requests), [
    q["path"] for q in requests
]
assert "korix-real-codex-probe" in result["stdout"], result["stdout"]
assert '"status":"completed"' in result["stdout"], result["stdout"]
print(
    json.dumps(
        {
            "client": version,
            "requests": len(requests),
            "mcp_calls": (2 if repair else 1) if external else calls,
            "status": "passed",
            "evidence_scope": "real client -> local fake Responses -> scoped MCP -> supervisor -> "
            + ("actual Go gateway/shared ledger" if external else "fake controller")
            + "; not Docker/broker/model/repair acceptance",
        },
        indent=2,
    ),
    file=sys.stderr if external else sys.stdout,
)
