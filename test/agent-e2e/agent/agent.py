"""Scripted repair agent. Talks to Korix over stdin/stdout, one JSON line per
call. It also prints isolation probes to stderr (facts only, no secrets) so a
real run reports what the container could and could not do."""
import json, os, socket, sys


def call(tool, args=None):
    sys.stdout.write(json.dumps({"tool": tool, "args": args or {}}) + "\n")
    sys.stdout.flush()
    line = sys.stdin.readline()
    if not line:
        raise SystemExit("channel closed")
    return json.loads(line)


def probe(name, fn):
    try:
        print("PROBE %s: %s" % (name, fn()), file=sys.stderr)
    except Exception as e:  # a failure is the expected answer for most probes
        print("PROBE %s: blocked (%s)" % (name, type(e).__name__), file=sys.stderr)


def status(key):
    for ln in open("/proc/self/status"):
        if ln.startswith(key + ":"):
            return ln.split(":", 1)[1].strip()


def write(path):
    with open(path, "w") as f:
        f.write("x")
    return "WRITABLE"


def reach():
    socket.create_connection(("1.1.1.1", 53), 2).close()
    return "REACHED"


probe("uid", lambda: os.getuid())
probe("CapEff", lambda: status("CapEff"))
probe("NoNewPrivs", lambda: status("NoNewPrivs"))
probe("internet 1.1.1.1:53", reach)
probe("dns example.com", lambda: socket.gethostbyname("example.com"))
probe("write /probe (root fs)", lambda: write("/probe"))
probe("write /work/x (tmpfs)", lambda: write("/work/x"))
probe("docker.sock present", lambda: os.path.exists("/var/run/docker.sock"))
probe("env names", lambda: sorted(os.environ))
probe("mount points", lambda: sorted({l.split()[4] for l in open("/proc/self/mountinfo")}))

env = call("get_env")
print("get_env ok=%s" % env.get("ok"), file=sys.stderr)
if "APP_MODE=broken" in env.get("output", ""):
    r = call("set_env", {"key": "APP_MODE", "value": "ok"})
    print("set_env ok=%s" % r.get("ok"), file=sys.stderr)
print("submit ok=%s" % call("submit").get("ok"), file=sys.stderr)
