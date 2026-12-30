#!/usr/bin/env python3
"""Tests a running OpenIgor device over the network and writes down the results.

selftest.py --at <address> --key <file with the web key> --device devices/<id> [--quiet-hours] [--no-questions]
"""
import argparse, datetime, json, os, re, sys, time, urllib.parse, urllib.request

sys.stdout.reconfigure(encoding='utf-8')
a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
a.add_argument('--at', required=True)
a.add_argument('--key', required=True, help='a file; it is never printed')
a.add_argument('--device', required=True)
a.add_argument('--quiet-hours', action='store_true', help='leave out what makes a noise')
a.add_argument('--no-questions', action='store_true', help='only what can be measured')
o = a.parse_args()
KEY = open(o.key, encoding='utf-8').read().strip()
desc = open(os.path.join(o.device, 'device.yaml'), encoding='utf-8').read()


def ask(path, method='GET', data=None, timeout=20):
    q = urllib.request.Request(f'http://{o.at}{path}', method=method, data=data, headers={'X-Igor-Key': KEY})
    with urllib.request.urlopen(q, timeout=timeout) as r:
        return r.read()


def health():
    return json.loads(ask('/bench/health'))


def act(what):
    ask('/bench/act?what=' + urllib.parse.quote(what), 'POST', b'')


def do(what):
    ask('/bench/do?what=' + urllib.parse.quote(what), 'POST', b'')


def drag(x0, y0, x1, y1, ms=250):
    ask(f'/bench/touch?drag={x0},{y0},{x1},{y1},{ms}', 'POST', b'')


def has(part):
    """whether the device's file describes this part"""
    m = re.search(rf'^{part}:(.*(?:\n[ \t]+.*)*)', desc, re.M)
    return bool(m) and 'driver:' in m.group(1)


rows = []


def note(what, ok, how):
    rows.append((what, ok, how))
    print(f"{ {True: 'pass', False: 'FAIL', None: '  - '}[ok] }  {what}: {how}", flush=True)


def person(what, question):
    if o.no_questions:
        return note(what, None, 'nobody was asked')
    r = input(f'\n{question} [y/n/skip] ').strip().lower()[:1]
    if r == 'y':
        note(what, True, 'a person says so')
    elif r == 'n':
        note(what, False, input('What was wrong? ') or 'a person says so')
    else:
        note(what, None, 'skipped')


try:
    h = health()
except Exception as e:
    sys.exit(f'The device does not answer: {type(e).__name__}. Is the address right, and the key?')
note('It answers', True, f"version {h['version']}, up for {h['up_s']} s")
note('Home Assistant is connected', bool(h.get('house')), 'yes' if h.get('house') else 'no')
note('Memory', h['from_system_mb'] < 400, f"{h['from_system_mb']} MB taken from the system")

t0, c0 = time.time(), health().get('cpu_s', 0)
time.sleep(10)
share = (health().get('cpu_s', 0) - c0) / (time.time() - t0)
note('Work while idle', share < .6, f'{share:.0%} of one processor core')

if has('screen'):
    # Such a finger moves nothing in the house: the device keeps what it does to itself.
    def swipes():
        act('home'); time.sleep(1.5); health()
        for _ in range(4):
            drag(650, 300, 150, 300); time.sleep(.7)
        s = health().get('screen') or {}
        said = f"{s.get('Frames')} frames, {s.get('Mean')} each, the slowest {s.get('Slowest')}"
        return float(re.sub(r'[^0-9.]', '', s.get('Mean', '0')) or 0) if s.get('Mean', '').endswith('ms') else 0, said
    _, first = swipes()
    ms, said = swipes()
    note('Swipes are smooth', 0 < ms < 17, f"{said}. The first time round: {first}")
    act('home')
    person('The picture', 'Are the colors right, is it the right way up, and was the swiping free of tearing?')
    act('off'); time.sleep(1.5)
    person('It goes dark', 'Is the screen completely dark now?')
    act('screen')
if has('touch'):
    person('Touch', 'Tap in all four corners, and swipe. Does it react where your finger is?')
if has('microphone'):
    quiet = min(health().get('mic_level', 0) for _ in range(5))
    note('The microphone gives sound', quiet > 0 and quiet < .5, f'level {quiet:.3f} in the room as it is')
    if not o.no_questions:
        input('\nPress Enter, then clap a few times. ')
        loud = 0
        for _ in range(20):
            loud = max(loud, health().get('mic_level', 0)); time.sleep(.15)
        note('It hears clapping', loud > quiet * 2, f'level {loud:.3f}')
        r = re.findall(r'\d+', input('\nSay the wake word ten times from 3 meters. How many times did it react? '))
        if r:
            note('Wake word from 3 meters', int(r[0]) >= 9, f'{r[0]} of 10')
if has('speaker'):
    if o.quiet_hours:
        note('Speaker', None, 'left out, it is quiet hours')
    else:
        do('ring'); time.sleep(4); do('quiet')
        person('Speaker', 'Was the ring clear, without crackling?')
if has('lights'):
    act('talk'); time.sleep(1); person('Lights', 'Do the lights gather at the front?'); act('stop')
if re.search(r'^  light: \{? ?driver', desc, re.M):
    if o.no_questions:
        note('Light sensor', None, f"it says {h.get('lux')} lux, and nobody covered it")
    else:
        input('\nCover the front of the device with your hand, then press Enter. '); dark = health().get('lux') or 0
        input('Take your hand away, or shine a light at it, then press Enter. '); light = health().get('lux') or 0
        note('Light sensor', light > dark, f'{dark:.0f} covered, {light:.0f} lux open')
if re.search(r'^  motion: \{? ?driver', desc, re.M):
    held = h.get('held', [0, False])
    note('Motion sensor', None if not held[1] else True, f'held at {held[0]} degrees' if held[1] else 'lying flat, or no answer')
b = h.get('battery')
if b:
    note('Battery', b['Volts'] > 3, f"{b['Volts']:.2f} V, {b['Percent']} %, {b['Celsius']:.0f} °C, {'charging' if b['Charging'] else 'not charging'}")

ok, bad, left = (sum(r[1] is v for r in rows) for v in (True, False, None))
now = datetime.date.today().isoformat()
out = os.path.join(o.device, 'tests'); os.makedirs(out, exist_ok=True)
p = os.path.join(out, now + '.md'); n = 2
while os.path.exists(p):
    p = os.path.join(out, f'{now}-{n}.md'); n += 1
with open(p, 'w', encoding='utf-8', newline='\n') as f:
    f.write(f"# Test on {now}\n\nOpenIgor {h['version']}. {ok} passed, {bad} failed, {left} not tested.\n\n| Test | Result | How it is known |\n|---|---|---|\n")
    for what, r, how in rows:
        f.write(f"| {what} | { {True: 'passed', False: '**failed**', None: 'not tested'}[r] } | {how.replace('|', '/')} |\n")
print(f'\n{ok} passed, {bad} failed, {left} not tested. Written to {p}')
sys.exit(1 if bad else 0)
