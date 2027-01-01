#!/usr/bin/env python3
"""Tests whatis.py and share.py without a device: python3 scripts_test.py"""
import re, sys
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).parent))
import share, whatis  # noqa: E402

bad = []


def check(ok, what):
    if not ok:
        bad.append(what)


# What is private goes, and what helps the next person stays. All of it is made up. The ^ only breaks the
# pattern where this file is read as text (the repo's own private-data check scans it too); d() takes it
# back out, so share.clean sees the real string.
d = lambda s: s.replace('^', '')
for text in [d('10^.0.0.5'), d('192.168^.1.2'), d('at 172.16^.0.2'), d('a1:b2:c3^:d4:e5:f6'), d('fe80::1a2b:3c4d^:5e6f:7a8b'),
             d('Serial^: ABC12345678'), d('psk^=hunter22'), d('password^: x'), d('R00N00AB^CDEFGH1'), d('somebody@some^where.net'),
             d(r'C:\Us^ers\martha\x'), d('/ho^me/martha/x'), 'echo.local', 'deadbeef01']:
    check(share.clean(text)[1], 'left in: ' + text)
for text in ['Fire OS 7.5.6.1', 'build 626536720', 'PS7561.2982N', 'kernel 6.18.56', 'A15996VY63BQ2D', 'S200123_210910_ROW', '0.7.1', 'MT8163', 'It has no serial number on it', 'lineage-21.0-20260102-nightly']:
    check(share.clean(text)[0] == text, 'taken out: ' + text)
check(share.clean("Martha's room", ['martha'])[0] == "[left out]'s room", 'a name that was given')

# The form on GitHub and the script name the same fields in the same order.
form = (whatis.ROOT / '.github/ISSUE_TEMPLATE/device-result.yml').read_text(encoding='utf-8')
fields = re.findall(r'^    id: (\w+)\n    attributes:\n      label: (.+)$', form, re.M)
check(fields[:-1] == share.FIELDS, 'the form and share.py differ: %s' % (set(fields[:-1]) ^ set(share.FIELDS)))

# Each name leads to one device, and each device that cannot be done is found as well.
seen = {}
for d in whatis.folders():
    for n in d['names']:
        check(seen.setdefault(n.lower(), d['id']) == d['id'], '%s is in %s and %s' % (n, seen[n.lower()], d['id']))
        check((whatis.match([n])[0] or {}).get('id') == d['id'], '%s does not lead to %s' % (n, d['id']))
for r in whatis.refused():
    for n in r['names']:
        check(n.lower() not in seen, '%s is in %s and under "Not now"' % (n, seen.get(n.lower())))
check(whatis.match(['TB-X606FA']) == (None, None), 'a longer name is another model')

print('\n'.join(bad) or 'whatis.py and share.py: ok, %d names of %d devices, %d that cannot be done now' % (len(seen), len(whatis.folders()), len(whatis.refused())))
sys.exit(bool(bad))
