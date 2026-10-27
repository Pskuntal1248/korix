"""Reference model-driven agent. It contains NO repair logic: every decision
comes from the model's reply. It only (1) shows the model the task and what
the tools returned, (2) parses one command per reply strictly, (3) runs it.
Talks to Korix over stdin/stdout, one JSON line per call. The container has no
network and no key; the llm tool is the only way to the model."""
import json, os, sys

MAX_TURNS = 8
TOOLS = """Reply with EXACTLY ONE line, nothing else, in one of these forms:
get_env
set_env NAME VALUE
submit
get_env shows the app's configuration. set_env changes one variable and
restarts the app. submit ends the run; use it only when you think the app is fixed."""


def call(tool, args=None):
    sys.stdout.write(json.dumps({"tool": tool, "args": args or {}}) + "\n")
    sys.stdout.flush()
    line = sys.stdin.readline()
    if not line:
        raise SystemExit("channel closed")
    return json.loads(line)


def parse(reply):
    lines = [l.strip() for l in reply.strip().splitlines() if l.strip()]
    if len(lines) != 1:
        return None
    parts = lines[0].split(None, 2)
    if parts == ["get_env"] or parts == ["submit"]:
        return parts[0], {}
    if len(parts) == 3 and parts[0] == "set_env":
        return "set_env", {"key": parts[1], "value": parts[2]}
    return None


task = os.environ.get("KORIX_TASK", "")
transcript = []
for turn in range(MAX_TURNS):
    prompt = task + "\n\n" + TOOLS + "\n\nHistory so far:\n" + "\n".join(transcript) + "\n\nYour next command:"
    r = call("llm", {"prompt": prompt})
    if not r.get("ok"):
        print("llm unavailable: %s" % r.get("error"), file=sys.stderr)
        raise SystemExit(2)  # stop; never submit without a model decision
    cmd = parse(r["output"])
    if cmd is None:
        transcript.append("(your last reply was not a valid single command)")
        continue
    tool, args = cmd
    res = call(tool, args)
    print("turn %d: %s ok=%s" % (turn, tool, res.get("ok")), file=sys.stderr)
    if tool == "submit":
        raise SystemExit(0)
    transcript.append("%s -> %s" % (r["output"].strip(), res.get("output") or res.get("error")))
print("turn limit reached without submit", file=sys.stderr)
raise SystemExit(3)
