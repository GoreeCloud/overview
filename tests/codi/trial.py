"""Tests the hourly comparison of the trial with two stand-ins for Overview. Usage: trial.py TRIAL_PROGRAM. Uses only this computer."""
import json, os, subprocess, sys, tempfile, threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

bad = 0
def ok(good, what, more=""):
    global bad
    if not good: bad += 1
    print("ok   " if good else "FAIL ", what, "" if good else more)

def page(**items):
    return {"sources": [{"id": "github", "name": "GitHub", "state": "current", "entities": [{"id": k, "values": {"open": v}} for k, v in items.items()], "changes": []}]}

class StandIn:
    """Answers with what `show` gives for the seconds since the start. An exception is a broken answer."""
    def __init__(self, show):
        me = self; self.show = show; self.start = time.monotonic()
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                try: status, body = 200, json.dumps(me.show(time.monotonic() - me.start)).encode()
                except ZeroDivisionError: status, body = 503, b""
                self.send_response(status); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
            def log_message(self, *a): pass
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler); self.port = self.server.server_port
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

def compared(go, codi, seconds=2):
    a, b = StandIn(go), StandIn(codi)
    with tempfile.TemporaryDirectory() as t:
        log = os.path.join(t, "log"); r = subprocess.run([sys.argv[1], "compare", str(a.port), str(b.port), log, str(seconds), "50"], capture_output=True, text=True, timeout=60)
        lines = open(log).read().splitlines(); total = subprocess.run([sys.argv[1], "summary", log], capture_output=True, text=True).stdout
    a.server.shutdown(); b.server.shutdown(); line = json.loads(lines[0])
    return line["result"], line["differences"], line["seconds"], r.returncode, len(lines), total

r = compared(lambda s: page(a=1, b=2), lambda s: page(a=1, b=2)); ok(r[:5] == ("same", [], 0, 0, 1) and "1 times the same, 0 different" in r[5], "the same at once", r)
r = compared(lambda s: page(a=1), lambda s: page(a=1 if s > 1 else 0)); ok(r[:2] == ("same", []) and r[3] == 0, "one is a little behind", r)
r = compared(lambda s: page(a=1, b=2), lambda s: page(a=1, b=3)); ok(r[:2] == ("different", ["github, b open: 2 in Go, 3 in Codi"]) and r[2] >= 2 and r[3] == 1 and "0 times the same, 1 different" in r[5], "a difference that stays", r)
# Something changes all the time, so there is no moment at which everything is the same. Each thing by itself is, sooner or later.
turn = lambda who: lambda s: page(**{k: int((s + (0.2 if who else 0) + i * 0.1) / 0.4) for i, k in enumerate("abcd")})
r = compared(turn(0), turn(1), 4); ok(r[:2] == ("same", []) and r[3] == 0, "always something new, and always one of them behind", r)
r = compared(turn(0), lambda s: {**turn(1)(s), "sources": [{**(p := turn(1)(s)["sources"][0]), "entities": p["entities"][:3] + [{"id": "d", "values": {"open": -1}}]}]}); ok(r[0] == "different" and len(r[1]) == 1 and r[1][0].startswith("github, d open: ") and r[1][0].endswith(" in Go, -1 in Codi"), "a wrong value among them is still found", r)
r = compared(lambda s: page(a=int(s * 10)), lambda s: page(a=int(s * 10) + 1000)); ok(r[0] == "different" and len(r[1]) == 1, "a value that is wrong, and changes", r)
r = compared(lambda s: page(a=1), lambda s: page(a=1) if s > 1 else 1 / 0); ok(r[:2] == ("same", []) and r[3] == 0, "one of them starts late", r)
r = compared(lambda s: page(a=1), lambda s: 1 / 0); ok(r[0] == "no answer" and r[1] == ["Codi: the answer was 503"] and r[3] == 1 and "1 without an answer" in r[5], "one of them never answers", r)
r = compared(lambda s: page(a=1) if s < 1 else 1 / 0, lambda s: page(a=2)); ok(r[0] == "no answer" and r[1] == ["Go: the answer was 503"] and r[3] == 1, "one of them stops", r)
r = subprocess.run([sys.argv[1], "compare", "1", "2"], capture_output=True, text=True); ok(r.returncode == 2 and "usage" in r.stderr, "wrong use", r)
print("failed" if bad else "all passed"); sys.exit(bad > 0)
