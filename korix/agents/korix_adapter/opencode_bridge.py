"""Narrow explicit OpenCode 1.19.5 Chat SSE facade, not a general proxy.

Only fixed MCP aliases and exact generation cap are accepted. Complete client
system/task text is retained as labelled context in the native initial message.
Provider execution, schema authority, accounting and refusal stay controller-side.
"""

import json
from .chat_bridge import ChatBridge, BoundedHTTPServer, strict_json
from http.server import BaseHTTPRequestHandler


class OpenCodeBridge:
    def __init__(self, controller_socket, catalog, max_tokens):
        if type(max_tokens) is not int or not 1 <= max_tokens <= 65536:
            raise ValueError("exact controller reply cap required")
        self.native = ChatBridge(controller_socket, catalog)
        self.cap = max_tokens
        self.catalog = catalog
        self.aliases = {"korix_" + t["name"]: t["name"] for t in catalog}

    def complete(self, request):
        fields = {
            "model",
            "messages",
            "tools",
            "tool_choice",
            "stream",
            "stream_options",
            "max_tokens",
        }
        if not isinstance(request, dict) or set(request) != fields:
            raise ValueError(
                "exact OpenCode request required; helper/title requests unsupported"
            )
        if (
            request["model"] != "korix-controller"
            or request["stream"] is not True
            or request["tool_choice"] != "auto"
            or not isinstance(request["stream_options"], dict)
            or set(request["stream_options"]) != {"include_usage"}
            or request["stream_options"]["include_usage"] is not True
            or type(request["max_tokens"]) is not int
            or request["max_tokens"] != self.cap
        ):
            raise ValueError("fixed OpenCode routing and generation required")
        expected = [
            {
                "type": "function",
                "function": {
                    "name": "korix_" + t["name"],
                    "description": t["description"],
                    "parameters": t["inputSchema"],
                },
            }
            for t in self.catalog
        ]
        # Client MCP discovery can reorder tools. Compare complete canonical
        # schemas as an unordered unique inventory, never drop or add a schema.
        incoming=request["tools"]
        if not isinstance(incoming,list) or len(incoming)!=len(expected):
            raise ValueError("only exact fixed MCP tools accepted")
        encode=lambda tool:json.dumps(tool,sort_keys=True,separators=(",", ":"))
        serialized=[encode(tool) for tool in incoming]
        if len(set(serialized))!=len(serialized) or sorted(serialized)!=sorted(encode(tool) for tool in expected):
            raise ValueError("only exact fixed MCP tools accepted")
        messages = request["messages"]
        if not isinstance(messages, list) or not 2 <= len(messages) <= 32:
            raise ValueError("bounded complete OpenCode history required")
        initial = messages[:2]
        if (
            any(
                not isinstance(m, dict)
                or set(m) != {"role", "content"}
                or not isinstance(m["content"], str)
                for m in initial
            )
            or initial[0]["role"] != "system"
            or initial[1]["role"] != "user"
        ):
            raise ValueError("complete initial client system and task text required")
        # Native transport allows one initial user message. Preserve both texts
        # verbatim inside a labelled JSON envelope, never truncate or summarize.
        envelope = json.dumps(
            {"client_context": initial[0]["content"], "task": initial[1]["content"]},
            separators=(",", ":"),
        )
        if len(envelope.encode()) > 16384:
            raise ValueError("client context/task exceed native initial bound")
        native = [{"role": "user", "content": envelope}]
        for message in messages[2:]:
            if not isinstance(message, dict):
                raise ValueError("history object required")
            copied = dict(message)
            if copied.get("role") == "assistant":
                if (
                    set(copied) != {"role", "content", "tool_calls"}
                    or copied["content"] not in ("", None)
                    or not isinstance(copied["tool_calls"], list)
                    or len(copied["tool_calls"]) != 1
                ):
                    raise ValueError("single complete tool call history required")
                call = strict_json(json.dumps(copied["tool_calls"][0]))
                if (
                    set(call) != {"id", "type", "function"}
                    or call["type"] != "function"
                    or not isinstance(call["function"], dict)
                    or set(call["function"]) != {"name", "arguments"}
                    or call["function"]["name"] not in self.aliases
                ):
                    raise ValueError("tool history outside fixed MCP aliases")
                call["function"]["name"] = self.aliases[call["function"]["name"]]
                copied["tool_calls"] = [call]
                copied["content"] = ""
            elif copied.get("role") == "tool":
                if set(copied) != {"role", "content", "tool_call_id"} or not isinstance(
                    copied["content"], str
                ):
                    raise ValueError("complete text tool result required")
            else:
                raise ValueError("later client/task/system messages unsupported")
            native.append(copied)
        result = self.native.complete(
            {
                "model": "korix-controller",
                "messages": native,
                "tools": [
                    {
                        "type": "function",
                        "function": {
                            "name": t["name"],
                            "description": t["description"],
                            "parameters": t["inputSchema"],
                        },
                    }
                    for t in self.catalog
                ],
            }
        )
        call = result["choices"][0]["message"]["tool_calls"][0]
        if call.get("function", {}).get("name") not in self.aliases.values():
            raise RuntimeError("controller returned unknown tool")
        call["function"]["name"] = "korix_" + call["function"]["name"]
        return result

    def handler(self):
        bridge = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                self.close_connection = True
                if self.path != "/v1/chat/completions":
                    self.reply(404, "unsupported local API path")
                    return
                try:
                    if (
                        len(self.headers.get_all("Content-Length", [])) != 1
                        or len(self.headers.get_all("Content-Type", [])) != 1
                        or self.headers.get("Transfer-Encoding")
                        or self.headers.get("Content-Type", "").split(";")[0]
                        != "application/json"
                    ):
                        raise ValueError("bounded JSON required")
                    length = int(self.headers["Content-Length"])
                    if not 0 < length <= 65536:
                        raise ValueError("bounded request required")
                    self.connection.settimeout(5)
                    raw = self.rfile.read(length)
                    if len(raw) != length:
                        raise ValueError("incomplete request")
                    result = bridge.complete(strict_json(raw))
                except (ValueError, TypeError, KeyError):
                    self.reply(400, "request outside pinned OpenCode bridge contract")
                    return
                except (RuntimeError, OSError):
                    self.reply(502, "controller model unavailable; stop attempt")
                    return
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                call = result["choices"][0]["message"]["tool_calls"][0]
                # Upstream response is fully checked/accounted before any SSE.
                # There is no fake token usage; authoritative usage stays private.
                for delta, finish in [
                    ({"role": "assistant", "tool_calls": [dict(call, index=0)]}, None),
                    ({}, "tool_calls"),
                ]:
                    event = {
                        "id": result["id"],
                        "created": result["created"],
                        "model": "korix-controller",
                        "object": "chat.completion.chunk",
                        "choices": [
                            {"index": 0, "delta": delta, "finish_reason": finish}
                        ],
                    }
                    self.wfile.write(
                        (
                            "data: " + json.dumps(event, separators=(",", ":")) + "\n\n"
                        ).encode()
                    )
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()

            def reply(self, status, message):
                raw = json.dumps({"error": {"message": message}}).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

        return Handler

    def server(self):
        return BoundedHTTPServer(("127.0.0.1", 0), self.handler())
