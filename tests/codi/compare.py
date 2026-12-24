"""Gives the Go version and the Codi version of Overview the same input, and compares every answer.

Usage: compare.py GO_PROGRAM CODI_PROGRAM [ROUNDS] [SEED]. Uses only this computer, and only invented data."""
import concurrent.futures as cf, copy, hashlib, http.client, json, os, pathlib, random, shutil, signal, socket, subprocess, sys, tempfile, threading, time
from datetime import datetime, timedelta, timezone

GO, CODI = (str(pathlib.Path(p).resolve()) for p in sys.argv[1:3]); ROUNDS = int(sys.argv[3]) if len(sys.argv) > 3 else 60; SEED = int(sys.argv[4]) if len(sys.argv) > 4 else random.randrange(1 << 32)
done, bad = 0, 0
def ok(good, what, more=''):
    global done, bad
    done += 1
    if not good: bad += 1; print(f'FAIL  {what}\n{str(more)[:3000]}', flush=True)
# Below the numbers that the system hands out by itself, and never the same one twice. It only asks whether somebody answers there.
# Opening the port to try it would hand it to any program that another thread starts at that moment.
PORTS = iter(range(10000 + os.getpid() % 5000, 32000)); LOCK = threading.Lock()
def free():
    while True:
        with LOCK: port = next(PORTS)
        with socket.socket() as s:
            if s.connect_ex(('127.0.0.1', port)): return port
def ask(port, path='/api/v1/overview', method='GET', headers={}):
    c = http.client.HTTPConnection('localhost', port, timeout=10); c.request(method, path, headers=headers); r = c.getresponse(); return r.status, {k.lower(): v for k, v in r.getheaders()}, r.read()
class Run:
    def __init__(self, program, *args):
        self.port = free(); self.p = subprocess.Popen([program, 'serve', '--port', str(self.port), *map(str, args)], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True); self.said = self.p.stdout.readline()
    def view(self, ready=lambda v: all(s['state'] != 'waiting' for s in v['sources'])):
        end = time.monotonic() + 10
        while True:
            v = json.loads(ask(self.port)[2])
            if ready(v) or time.monotonic() > end: return v
            time.sleep(.01)
    def stop(self, how=signal.SIGTERM):
        if self.p.poll() is None: self.p.send_signal(how)
        out, err = self.p.communicate(timeout=20); return self.p.returncode, err
def calm(v):
    """Without the moments that differ from run to run."""
    v = copy.deepcopy(v); v.pop('generated_at')
    for s in v['sources']:
        for k in ('last_success', 'last_attempt', 'next_attempt'): s[k] = k in s
        for c in s['changes']: c['at'] = 'then'
        # The invented ones count from the start of the program.
        if v['sample'] and s['entities']:
            t = [datetime.fromisoformat(x[:19] + '+00:00') for e in s['entities'] for x in (e['observed_at'], e['values'].get('last-push', e['observed_at']))]; s['entities'] = [{**e, 'observed_at': 0, 'values': {**e['values'], 'last-push': 0}} for e in s['entities']] + [[str(t[0] - x) for x in t]]
    return v
def both(args, what, ready=None, change=lambda: None):
    """Starts both, and compares what they show."""
    got, why = [], []
    for program in (GO, CODI):
        r = Run(program, *args)
        if not r.said: code, err = r.stop(); got.append(('no start', code)); why.append(err); continue
        got.append(calm(r.view(ready) if ready else r.view())); code, err = r.stop(); ok(code == 0 and not err, f'{what}: ends well', (program, code, err))
    ok(got[0] == got[1], what, f'{why}\nGo:   {json.dumps(got[0])}\nCodi: {json.dumps(got[1])}'); return got

def stamp(R, now, most): return now - timedelta(seconds=R.choice([0, 5, R.randrange(1, most), most - 60, most + 60, -200, -400]))
def text(R, t): return R.choice([t.strftime('%Y-%m-%dT%H:%M:%SZ'), t.isoformat(), t.astimezone(timezone(timedelta(hours=-6))).isoformat()])
def resources(R, slot, now):
    total = R.choice([1, 100, 8 << 30, (1 << 55) - 1]); return {'schema_version': 1, 'scope': 'local_root_and_memory', 'slot': slot, 'observed_at': text(R, stamp(R, now, 1800)), 'capacity_crosscheck': R.choice(['matched', 'matched', 'different']), 'memory_available_bytes': R.randrange(total + 1), 'memory_total_bytes': total, 'root_use_percent': R.choice([0, 79, 80, 100, R.randrange(101)]), 'more': [1, {'x': None}]}
def details(R, slot, now):
    data = {'installed': R.random() < .7, 'local_runtime': R.choice(['observed', 'observed', 'observed', 'missing', '']), 'containers': {k: R.choice([0, 0, 1, 7]) for k in ('running', 'created', 'exited', 'paused', 'dead', 'removing', 'restarting', 'odd') if k == 'running' or R.random() < .5}}
    return {'schema': 1, 'kind': 'extended-inventory-preview', 'slot': slot, 'observed_at': text(R, stamp(R, now, 7200)), 'sections': {'docker': {'state': R.choice(['observed', 'observed', 'refused']), 'data': data}, 'system_services': {'data': R.choice([{'failed': 0}, {'failed': 0}, {'failed': 2}, {}, {'failed': None}])}}}
def places(j, at=()):
    if isinstance(j, dict):
        for k in j: yield (*at, k); yield from places(j[k], (*at, k))
    elif isinstance(j, list):
        for i in range(len(j)): yield (*at, i); yield from places(j[i], (*at, i))
def damage(R, j):
    """Changes one value, or takes it away."""
    j = copy.deepcopy(j); *path, last = R.choice(list(places(j))); x = j
    for p in path: x = x[p]
    how = R.randrange(8)
    if how == 0 and isinstance(x, dict): del x[last]
    else: x[last] = [None, 'x', -1, 1.5, True, [], {}, 1 << 40][how]
    return j
def folder(R, d, now):
    d.mkdir(mode=0o700, exist_ok=True); [p.unlink() for p in d.iterdir()]; slots = ['alpha', 'beta', 'gamma-2', 'delta', 'epsilon']; host = lambda make: [{'slot': s, 'observation': make(R, s, now) if R.random() < .8 else None} for s in R.sample(slots, R.randrange(5))]
    for name, j in {'current.json': resources(R, 'alpha', now), 'extended-current.json': details(R, 'alpha', now), 'fleet-current.json': {'schema_version': 1, 'kind': 'private-fleet-inventory', 'hosts': host(resources)}, 'extended-fleet-current.json': {'schema': 1, 'kind': 'extended-fleet-preview', 'hosts': host(details)}}.items():
        if R.random() < .15: continue
        if R.random() < .08: j = damage(R, j)
        raw = json.dumps(j).encode(); p = d / name; odd = R.random()
        if odd < .01: raw = raw[:R.randrange(len(raw))]
        if odd > .99: raw = b' ' * 300000 + raw
        p.write_bytes(raw); p.chmod(0o600)
        if .5 < odd < .51: p.chmod(0o640)
        if .52 < odd < .53: p.rename(d / 'elsewhere'); p.symlink_to('elsewhere')

CATALOG = ['continuity-witness', 'recovery-passport', 'trust-continuity', 'privacy-decision-receipt', 'family-continuity', 'offline-assurance', 'build-concordance']
def lens(R, now):
    row = lambda c: {'capability': c, 'reported_stage': R.choice(['proposed', 'local-tested', 'hosted-tested-draft', 'merged-source', 'blocked']), 'observed_at': (now - timedelta(seconds=R.choice([1, 86000, 87000, 10 ** 7]))).strftime('%Y-%m-%dT%H:%M:%SZ'), 'evidence_sha256': hashlib.sha256(c.encode()).hexdigest()}
    j = {'schema': 1, 'observations': [row(c) for c in R.sample(CATALOG, R.randrange(8))]}
    if R.random() < .3: j = damage(R, j)
    raw = json.dumps(j)
    if R.random() < .05: raw = raw.replace('"schema": 1', '"schema": 1, "schema": 1')
    if R.random() < .05: raw = raw.replace('Z"', '+00:00"')
    return raw.encode()

def one(i, home):
    R = random.Random(f'{SEED} {i}'); d = home / str(i); d.mkdir(mode=0o700); now = datetime.now(timezone.utc)
    folder(R, d / 'reports', now); both(['--servers', d / 'reports'], f'reports {i}')
    (d / 'lens.json').write_bytes(raw := lens(R, now)); pin = hashlib.sha256(raw).hexdigest(); both(['--assurance', d / 'lens.json', '--assurance-sha256', pin if R.random() < .95 else 'a' * 64], f'assurance {i}')
    # Each goes on with what the other one saved, whatever the order is.
    ends = []
    for order in ((GO, GO, GO), (CODI, CODI, CODI), (GO, CODI, GO), (CODI, GO, CODI)):
        r2 = random.Random(f'{SEED} {i} again'); data = d / 'data'; shutil.rmtree(data, ignore_errors=True); seen = []
        for k, program in enumerate(order):
            folder(r2, d / 'reports', now); r = Run(program, '--servers', d / 'reports', '--data', data)
            if not r.said: seen.append(('no start', r.stop())); break
            view = r.view(lambda v: all('next_attempt' in s for s in v['sources'])); seen.append(calm(view)); ok(r.stop()[0] == 0, f'saved {i}: ends well')
            kept = json.loads((data / 'servers.json').read_text())['record'] if (data / 'servers.json').exists() else {}; kept.pop('at', 0); [c.pop('at') for c in kept.get('changes', [])]; kept['entities'] = kept.get('entities') or []; seen.append(kept)
            if (data / 'servers.json').exists(): ok((data / 'servers.json').stat().st_mode & 0o777 == 0o600, 'the saved file is private')
        ends.append(seen)
    ok(all(e == ends[0] for e in ends), f'saved {i}', '\n'.join(json.dumps(e)[:1400] for e in ends))

def main():
    home = pathlib.Path(tempfile.mkdtemp())
    try:
        with cf.ThreadPoolExecutor(4) as pool: [f.result() for f in [pool.submit(one, i, home) for i in range(ROUNDS)]]
        # The invented sources, after they were read twice.
        steady = lambda v: v['sources'][0]['changes'] != [] and v['sources'][2]['state'] == 'delayed'
        a, b = both(['--sample'], 'the invented sources', steady) ; ok(len(a['sources']) == 5 and a['sample'], 'there are five of them')
        # Pages, headers and refusals.
        g, c = Run(GO, '--sample'), Run(CODI, '--sample'); named = lambda port, h: {k: v.replace('PORT', str(port)) for k, v in h.items()}
        KEEP = ['content-type', 'content-security-policy', 'x-content-type-options', 'referrer-policy', 'cross-origin-opener-policy', 'cross-origin-resource-policy', 'cache-control', 'allow', 'access-control-allow-origin', 'server', 'set-cookie']
        for method, path, h in [('GET', p, {}) for p in ('/', '/app.js', '/app.css', '/gc-tokens.css', '/icon.svg', '/index.html', '/static/index.html', '/favicon.ico', '/?x=1', '/api/v1', '/api/v1/overview/', '/api/v1/overview?x=1')] + [('HEAD', '/', {}), ('HEAD', '/api/v1/overview', {}), ('HEAD', '/none', {}), ('POST', '/', {}), ('DELETE', '/api/v1/overview', {}), ('OPTIONS', '/', {}), ('PUT', '/', {'X-HTTP-Method-Override': 'GET'})] + [('GET', '/api/v1/overview', {'Sec-Fetch-Site': s}) for s in ('same-origin', 'none', 'same-site', 'cross-site', 'odd')] + [('GET', '/', {'Host': n}) for n in ('localhost:PORT', '127.0.0.1:PORT', 'LOCALHOST:PORT', 'localhost', 'localhost:1', 'evil.example:PORT', '[::1]:PORT', 'localhost.:PORT')]:
            x, y = (ask(r.port, path, method, named(r.port, h)) for r in (g, c)); live = path.startswith('/api/v1/overview') and x[0] == 200 and method == 'GET'
            ok(x[0] == y[0] and [x[1].get(k) for k in KEEP] == [y[1].get(k) for k in KEEP] and (live or x[2] == y[2]), f'{method} {path} {h}', f'{x}\n{y}')
        [ok(r.stop()[0] == 0, 'ends well') for r in (g, c)]
        # Command lines that both take, or both refuse with the same exit code.
        pin = 'a' * 64
        for line in ('--port 0', '--port 70000', '--port x', '--port', '--sample --github Example', '--sample --servers d', f'--sample --assurance f --assurance-sha256 {pin}', '--assurance f', f'--assurance-sha256 {pin}', '--github ../x', '--github -a', '--github a-', '--address 0.0.0.0', 'extra', '--sample extra', '--sample --data d', '--sample=maybe', '-x'):
            codes = [subprocess.run([p, 'serve', *line.split()], capture_output=True, timeout=10, cwd=home).returncode for p in (GO, CODI)]; ok(codes == [2, 2], f'refuses {line}', codes)
        both([], 'no sources')
        d = home / 'open'; d.mkdir(); d.chmod(0o755); ok(all(subprocess.run([p, 'serve', '--data', d], capture_output=True, timeout=10).returncode == 2 for p in (GO, CODI)), 'a folder that others can open is refused')
        # Only one of them can use a folder at a time.
        for a, b in ((GO, CODI), (CODI, GO), (CODI, CODI)):
            r = Run(a, '--data', home / 'one'); p = subprocess.run([b, 'serve', '--port', str(free()), '--data', home / 'one'], capture_output=True, text=True, timeout=10); ok(p.returncode == 2 and 'already using' in p.stderr, 'one at a time', p); r.stop()
        # Saved files that are damaged, or belong to something else, are left alone, and nothing starts.
        R = random.Random(SEED); f = home / 'reports'; now = datetime.now(timezone.utc)
        while True:
            folder(R, f, now); r = Run(CODI, '--servers', f, '--data', home / 'kept'); r.view(); r.stop()
            if (home / 'kept/servers.json').exists() and (good := (home / 'kept/servers.json').read_bytes()).count(b'"id"') > 1: break
        def again(record): text = json.dumps(record, separators=(',', ':')); return json.dumps({'schema': 1, 'sha256': hashlib.sha256(text.encode()).hexdigest(), 'record': 0}, separators=(',', ':')).replace('"record":0', '"record":' + text).encode()
        whole = json.loads(good); rec = whole['record']; cases = [('one letter', good.replace(b'"name":', b'"nane":', 1) if b'"name":' in good else good[:-9]), ('half', good[:len(good) // 2]), ('empty', b''), ('version', good.replace(b'"schema":1', b'"schema":2')), ('no object', b'[]')]
        cases += [('future', again({**rec, 'at': '2090-01-01T00:00:00Z'})), ('source', again({**rec, 'source': 'github'})), ('subject', again({**rec, 'subject': 'x'})), ('no time', again({k: v for k, v in rec.items() if k != 'at'}))] + [(f'damage {i}', again(damage(R, rec))) for i in range(ROUNDS)]
        for name, raw in cases:
            starts = []
            for p in (GO, CODI):
                (home / 'kept/servers.json').write_bytes(raw); (f / 'x').touch(); [q.unlink() for q in f.iterdir()]; r = Run(p, '--servers', f, '--data', home / 'kept')
                starts.append(calm(r.view(lambda v: v['sources'][0].get('next_attempt'))) if r.said else 'refused'); r.stop(); ok(r.said or (home / 'kept/servers.json').read_bytes() == raw, f'a refused file is left alone: {name}')
            # Go reads an empty value as 0. The Codi version refuses the file, because nobody measured that 0.
            hollow = name.startswith('damage') and starts[1] == 'refused' and b'null' in raw and starts[0] != 'refused'
            ok((starts[0] == starts[1] or hollow) and (name.startswith('damage') or starts[0] == 'refused'), f'a saved file with {name}', '\n'.join(json.dumps(s) for s in starts) + raw.decode()[-1500:] )
        # Killed at random moments, it always starts again with what it had.
        shutil.rmtree(home / 'kept'); r3 = random.Random(SEED + 1)
        while True:
            folder(r3, f, now)
            if len(list(f.iterdir())) == 4: r = Run(CODI, '--servers', f, '--data', home / 'kept'); v = r.view(); r.stop()
            if len(list(f.iterdir())) == 4 and v['sources'][0]['entities']: break
        for i in range(ROUNDS):
            r = Run(CODI, '--servers', f, '--data', home / 'kept'); time.sleep(R.random() * .03); r.stop(signal.SIGKILL)
            r = Run(CODI, '--servers', f, '--data', home / 'kept'); fine = r.said != '' and r.view()['sources'][0]['entities'] == v['sources'][0]['entities']; r.stop(); left = [n for n in os.listdir(home / 'kept') if n.startswith('.new-')]; ok(fine and not left, f'killed {i}', left)
    finally: shutil.rmtree(home, ignore_errors=True)
    print(f'The Codi version of Overview next to the Go version: {done} checks, {bad} failed, seed {SEED}'); sys.exit(bad > 0)
main()
