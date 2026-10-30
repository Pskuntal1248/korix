"""A single, serialized controller pipe. All tool and model effects stay outside
this process. Application/tool output is data, never a routing instruction."""
import json
import threading
from .jsonwire import strict_json

MAX_LINE = 1024 * 1024

class Channel:
    def __init__(self, reader, writer):
        self.reader, self.writer = reader, writer
        self.lock = threading.Lock()
        self.closed = False

    def call(self, tool, args=None):
        if args is None:
            args = {}
        if not isinstance(tool, str) or not isinstance(args, dict):
            raise ValueError("invalid controller request")
        body = json.dumps({"tool": tool, "args": args}, separators=(",", ":"), allow_nan=False)
        if len(body.encode()) > MAX_LINE:
            raise ValueError("controller request too large")
        with self.lock:
            if self.closed:
                raise RuntimeError("controller channel closed")
            try:
                self.writer.write(body + "\n")
                self.writer.flush()
                raw = self.reader.readline(MAX_LINE + 1)
            except Exception:
                self.closed = True
                raise RuntimeError("controller channel unavailable") from None
            if not raw or len(raw.encode()) > MAX_LINE or not raw.endswith("\n"):
                self.closed = True
                raise RuntimeError("controller channel incomplete")
            try:
                result = strict_json(raw)
                if not isinstance(result, dict) or not isinstance(result.get("ok"), bool):
                    raise ValueError("response shape")
            except (ValueError, TypeError, RecursionError):
                self.closed = True
                raise RuntimeError("controller channel invalid") from None
            if result["ok"] is False or tool == "submit":
                self.closed = True
            return result
