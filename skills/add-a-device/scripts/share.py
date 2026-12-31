#!/usr/bin/env python3
"""Prepares what somebody wants to share about a device: a text without what is private, and a link that opens it on GitHub.

    share.py start devices/<id>        writes a draft into backups/, which git ignores. Fill it in
    share.py check <draft>             takes out what looks private, and shows the text as it would be public
             --hide "word" ...         words only this home knows: its Wi-Fi, people, rooms, the device's name
    share.py link <draft>              prints a link to a form on GitHub that is filled in already. Only after the person's yes

Nothing is sent by this script. Opening the link tells GitHub the text, and the person presses the button there.
"""
import re, sys, time, urllib.parse
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
FORM = 'https://github.com/bruhautomation/igor/issues/new'
LONGEST = 7000      # GitHub turns down a longer address
# The fields of .github/ISSUE_TEMPLATE/device-result.yml, and what each asks.
FIELDS = [('device', 'Device and model number'), ('result', 'How far it got'), ('igor', "Igor's version"), ('before', 'What was on it before'), ('works', 'What works'),
          ('fails', 'What does not work'), ('tested', 'How it was tested'), ('back', 'The way back'), ('next', 'What the next person should know')]
# The same as in cmd/igorcheck/private.go, and stricter: here nobody misses a word that was taken out.
# Four numbers with points are an address, or a version of Fire OS such as 7.5.6.1: those have small numbers.
PRIVATE = [('a hardware address', r'(?i)\b[0-9a-f]{2}([:-][0-9a-f]{2}){5}\b'), ('a network address', r'\b(?:(?:10|11|127|169|172|192)(?:\.\d{1,3}){3}|(?=[\d.]*(?:\b[3-9]\d|\b\d{3})\b)\d{1,3}(?:\.\d{1,3}){3})\b'), ('a network address', r'(?i)\b(?=[0-9a-f:]*[a-f0-9]:)(?:[0-9a-f]{1,4}:){3,7}[0-9a-f]{1,4}\b'),
           ('an e-mail address', r'(?i)\b[a-z0-9._%+-]+@[a-z0-9-]+(\.[a-z0-9-]+)*\.[a-z]{2,}\b'), ('a network, password or key', r'(?i)\b(ssid|psk|passphrase|password|secret|token|api[_-]?key)\b"?\s*[=:]\s*\S.*'),
           ('a serial number', r'(?i)\b(serial(?: ?(?:no|number))?|s/n)\b\.?"?\s*(?:[=:]|is)\s*"?\S+'), ('a long number', r'\b(?=[A-Z0-9]*\d)(?=[A-Z0-9]*[A-Z])[A-Z0-9]{15,}\b'),
           ('a long number', r'\b(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{8,}\b'), ("a person's folder", r'(?i)(?:/home/|/Users/|\\Users\\)[^\s/\\]+'), ("a home's own address", r'(?i)\b[\w-]+\.(?:local|lan|home|ui\.nabu\.casa|duckdns\.org)\b')]


def read(draft):
    parts = re.split(r'^## (.+)$', Path(draft).read_text(encoding='utf-8'), flags=re.M)[1:]
    has = {h.strip(): re.sub(r'<!--.*?-->', '', b, flags=re.S).strip() for h, b in zip(parts[::2], parts[1::2])}
    unknown = set(has) - {l for _, l in FIELDS}
    if unknown:
        sys.exit('Not a heading of the form: %s' % ', '.join(sorted(unknown)))
    return {i: has.get(l, '') for i, l in FIELDS}


def write(draft, has):
    Path(draft).write_text('\n'.join('## %s\n\n%s\n' % (l, has[i]) for i, l in FIELDS), encoding='utf-8', newline='\n')


def clean(text, hide=()):
    """The text without what looks private, and what kinds of things were taken out."""
    out = []
    for what, is_ in PRIVATE:
        text, n = re.subn(is_, '[left out]', text)
        out += [what] * n
    for w in sorted(hide, key=len, reverse=True):
        if w.strip():
            text, n = re.subn(r'(?i)(?<!\w)%s(?!\w)' % re.escape(w.strip()), '[left out]', text)
            out += ['a word you named'] * n
    return text, out


def start(folder):
    d = ROOT / 'devices' / Path(folder).name
    t = (d / 'device.yaml').read_text(encoding='utf-8') if (d / 'device.yaml').exists() else ''
    get = lambda k: (re.findall(r'^%s: *(.+?) *(?:#.*)?$' % k, t, re.M) or [''])[0]
    has = {i: '<!-- fill in, or leave empty -->' for i, _ in FIELDS}
    if t:
        has['device'] = ' '.join(x for x in (get('maker'), get('name')) if x) + (', ' + get('model') if get('model') else '')
    tests = sorted((d / 'tests').glob('*.md'))
    if tests:
        r = tests[-1].read_text(encoding='utf-8')
        rows = [[c.strip() for c in l.strip('| \n').split('|')] for l in r.splitlines() if l.startswith('|')][2:]
        say = lambda how: '\n'.join('- %s: %s' % (c[0], c[2]) for c in rows if len(c) > 2 and c[1].lower() == how)
        has['works'], has['tested'] = say('passed') or has['works'], 'The self-test of %s, and: <!-- what a person saw and heard -->' % tests[-1].stem
        has['fails'] = '\n'.join(x for x in (say('failed'), say('not tested') and 'Not tested:\n' + say('not tested')) if x) or has['fails']
        has['igor'] = (re.findall(r'(?:Igor|OpenIgor) (\d[\w.]*\d)', r) or [has['igor']])[0]
    to = ROOT / 'backups' / ('report-%s-%s.md' % (Path(folder).name, time.strftime('%Y%m%d-%H%M')))
    to.parent.mkdir(exist_ok=True)
    write(to, has)
    print('A draft: %s\nFill in each part. "It did not work, and this is where it stopped" helps as much as a success.\nThen: share.py check "%s" --hide "<Wi-Fi name>" --hide "<names of people and rooms>"' % (to, to))


def check(draft, hide):
    has, out = read(draft), []
    for i in has:
        has[i], n = clean(has[i], hide)
        out += n
    write(draft, has)
    print(Path(draft).read_text(encoding='utf-8'))
    print('---')
    print('Left out: %s.' % ', '.join('%d x %s' % (out.count(k), k) for k in sorted(set(out))) if out else 'Nothing in it looked private.')
    empty = [l for i, l in FIELDS if not has[i]]
    if empty:
        print('Still empty: %s.' % ', '.join(empty))
    print('A program cannot know every name. Read it, show it to the person as it is, and go on only after their yes.')


def link(draft):
    has = read(draft)
    if any(clean(v)[1] for v in has.values()):
        sys.exit('There is something in it that looks private. First: share.py check "%s"' % draft)
    missing = [l for i, l in FIELDS if i in ('device', 'result', 'tested') and not has[i]]
    if missing:
        sys.exit('Needed: %s.' % ', '.join(missing))
    q = {'template': 'device-result.yml', 'title': 'Device: %s: %s' % (has['device'], has['result'])}
    q['title'] = q['title'][:120]
    left = []
    for i, l in FIELDS:
        if has[i]:
            more = dict(q, **{i: has[i]})
            if len(FORM + '?' + urllib.parse.urlencode(more, quote_via=urllib.parse.quote)) > LONGEST:
                left.append(l)
            else:
                q = more
    print(FORM + '?' + urllib.parse.urlencode(q, quote_via=urllib.parse.quote))
    print('\nOpen it, read it once more, tick the box and press the button to send it. It needs a GitHub account.')
    if left:
        print('Too long for a link, so copy these parts from the draft: %s.' % ', '.join(left))


if __name__ == '__main__':
    sys.stdout.reconfigure(encoding='utf-8', errors='replace')
    a = sys.argv[1:]
    hide = [a[i + 1] for i in range(len(a) - 1) if a[i] == '--hide']
    if len(a) >= 2 and a[0] == 'start':
        start(a[1])
    elif len(a) >= 2 and a[0] == 'check':
        check(a[1], hide)
    elif len(a) == 2 and a[0] == 'link':
        link(a[1])
    else:
        print(__doc__)
