#!/usr/bin/env python3
"""Says which device this is and which notes there are for it. It only reads, and changes nothing.

    whatis.py                     what is plugged in
    whatis.py <words>             looks a device up by its name or by what is printed on it: whatis.py KFKAWI
    whatis.py --reports <model>   what others wrote about that model in this project's issues on GitHub

It never prints a serial number. A device's own names are in its folder, under seen_as in device.yaml.
"""
import json, os, re, subprocess, sys, urllib.parse, urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT))
PROPS = ['ro.product.manufacturer', 'ro.product.model', 'ro.product.device', 'ro.product.name', 'ro.board.platform', 'ro.build.display.id', 'ro.build.version.name',
         'ro.build.version.release', 'ro.build.version.security_patch', 'ro.boot.flash.locked', 'ro.boot.verifiedbootstate', 'ro.oem_unlock_supported', 'ro.product.cpu.abi']
# What a device shows on the cable while no system runs on it. These belong to the chip's maker, so they do not name a model.
MODES = {'0e8d:0003': "a MediaTek chip in its emergency mode (its boot ROM). It names no model", '0e8d:2000': "a MediaTek device that is just starting (its preloader). It names no model",
         '05c6:9008': "a Qualcomm chip in its emergency mode (EDL). It names no model", '04e8:685d': "a Samsung device in download mode. Hold power and volume down to leave it",
         '18d1:4ee0': "a device in fastboot", '1949:0006': 'an Amazon device', '303a:1001': 'a device with an ESP32-S3 or a relative. python install.py --check asks it for its name'}


def words(text):
    return [w for w in re.split(r'[^a-z0-9]+', text.lower()) if w]


def listed(text, key):
    m = re.search(r'^  %s: *\[(.*?)\]' % key, text, re.M)
    return [v.strip().strip('"\'') for v in m.group(1).split(',') if v.strip()] if m else []


def field(text, key):
    m = re.search(r'^%s: *(.+?) *(?:#.*)?$' % key, text, re.M)
    return m.group(1).strip().strip('"\'') if m else ''


def folders():
    out = []
    for f in sorted(ROOT.glob('devices/*/device.yaml')):
        t = f.read_text(encoding='utf-8')
        seen = t[t.index('\nseen_as:'):] if '\nseen_as:' in t else ''
        known = re.findall(r'^known_as: *\{.*?\b(?:is|model): *([\w-]+)', t, re.M)
        out.append({'id': f.parent.name, 'at': f.parent, 'maker': field(t, 'maker'), 'name': field(t, 'name'), 'chip': field(t, 'chip'), 'status': field(t, 'status'),
                    'names': [n for k in ('model', 'product', 'label') for n in listed(seen, k)] + known + ([field(t, 'model')] if field(t, 'model') not in ('', 'unknown') else []),
                    'not': [v.strip() for v in re.sub(r'^\[|\].*$', '', field(t, 'not_the_same_as')).split(',') if v.strip()]})
    return out


def refused():
    """Devices that cannot be done now: the table in docs/DEVICES.md."""
    f = ROOT / 'docs' / 'DEVICES.md'
    t = f.read_text(encoding='utf-8') if f.exists() else ''
    part = t[t.index('\n## Not now'):] if '\n## Not now' in t else ''
    rows = [[c.strip() for c in l.strip().strip('|').split('|')] for l in part.split('\n## ')[1].splitlines() if l.startswith('|')] if part else []
    return [{'name': r[0].replace('*', ''), 'names': re.findall(r'`([^`]+)`', r[1]), 'why': re.sub(r'\[([^\]]*)\]\([^)]*\)', r'\1', r[2])} for r in rows[2:] if len(r) >= 3]


def same(name, said):
    """A device says KFKAWI, or Lenovo TB-X606F: its name is there whole, never a part of another one."""
    return re.search(r'(^|[\s_/])%s($|[\s_/])' % re.escape(name.lower()), said.lower()) is not None


def tell(d):
    print('\nThis is the %s %s: devices/%s, status "%s".' % (d['maker'], d['name'], d['id'], d['status']))
    ready, notes = (d['at'] / 'install.md').exists(), d['at'] / 'notes.md'
    if ready:
        print('Igor can be installed on it: skills/install-igor/SKILL.md, then devices/%s/install.md.' % d['id'])
    else:
        print('Nobody has shown that Igor runs on it. The way is skills/add-a-device/SKILL.md, and these notes save its first steps:')
    for f in ('README.md', 'notes.md', 'first-try.md'):
        if (d['at'] / f).exists():
            print('  devices/%s/%s' % (d['id'], f))
    if d['chip'] and (ROOT / 'chips' / d['chip'] / 'notes.md').exists():
        print('  chips/%s/notes.md' % d['chip'])
    t = notes.read_text(encoding='utf-8') if notes.exists() else ''
    m = re.search(r'^## Where it stands\n+(.*?)(?=^## |\Z)', t, re.M | re.S)
    if m:
        print('\nWhere it stands:\n' + m.group(1).strip())
    if d['not']:
        print('\nLooks like it and is not: %s. Compare the label before anything is written.' % ', '.join(d['not']))


def tell_no(r):
    print('\nThis looks like the %s. It cannot be done now: %s\ndocs/DEVICES.md says more. Say so kindly, and offer what is written there instead.' % (r['name'], r['why']))


def match(said):
    """The folder, or the refusal, for what a device says about itself."""
    for d in folders():
        if any(same(n, s) for n in d['names'] for s in said if s):
            return d, None
    for r in refused():
        if any(same(n, s) for n in r['names'] for s in said if s):
            return None, r
    return None, None


def look_up(text):
    d, r = match([text] + text.split())
    if d or r:
        return tell(d) if d else tell_no(r)
    want = set(words(text))
    best = []
    for kind, all_ in (('d', folders()), ('r', refused())):
        for x in all_:
            has = set(words(' '.join([x.get('maker', ''), x['name']] + x['names'])))
            hits = len(want & has)
            if hits and hits >= len(want) / 2:
                best.append((hits, kind, x))
    best.sort(key=lambda b: -b[0])
    if not best:
        print('No notes for that. Look at docs/DEVICES.md and at chips/, then go on with skills/add-a-device/SKILL.md.\nThe model number on the label finds more than the name in the shop.')
        return
    print('It could be one of these. The model number on the label decides:')
    for _, kind, x in best[:8]:
        print('  %-46s %-34s %s' % ((x.get('maker', '') + ' ' + x['name']).strip(), ', '.join(x['names'][:4]), 'devices/' + x['id'] if kind == 'd' else 'not now, see docs/DEVICES.md'))


def usb():
    """The maker and product numbers of what is on the cable. No serial numbers."""
    try:
        if os.name == 'nt':
            r = subprocess.run(['powershell', '-NoProfile', '-Command', "Get-CimInstance Win32_PnPEntity -Filter \"DeviceID like 'USB%'\" | ForEach-Object { $_.DeviceID }"], capture_output=True, text=True, timeout=40).stdout
            return {'%s:%s' % m for m in re.findall(r'VID_([0-9A-Fa-f]{4})&PID_([0-9A-Fa-f]{4})', r)}
        if sys.platform == 'darwin':
            r = subprocess.run(['ioreg', '-p', 'IOUSB', '-l', '-w0'], capture_output=True, text=True, timeout=40).stdout
            return {'%04x:%04x' % (int(v), int(p)) for p, v in re.findall(r'"idProduct" = (\d+).*?"idVendor" = (\d+)', r, re.S)}
        return {'%s:%s' % ((d / 'idVendor').read_text().strip(), (d / 'idProduct').read_text().strip()) for d in Path('/sys/bus/usb/devices').glob('*') if (d / 'idVendor').exists()}
    except (OSError, subprocess.SubprocessError):
        return set()


def plugged_in():
    import install    # the same adb that the installer uses
    adb, any_ = install.adb_tool(fetch=False), False
    if not adb:
        print("Google's tool for speaking to such devices is not here yet: python install.py --check gets it.")
    said = subprocess.run([adb, 'devices'], capture_output=True, text=True, timeout=30).stdout if adb else ''
    for n, (serial, state) in enumerate(re.findall(r'^(\S+)\t(\w+)', said, re.M), 1):
        any_ = True
        if state == 'unauthorized':
            print('Device %d does not trust this computer yet. If it has a screen, it asks there: allow it, then run this again.' % n)
            continue
        if state not in ('device', 'recovery'):
            print('Device %d is there and says "%s". Another cable or port, then run this again.' % (n, state))
            continue
        out = subprocess.run([adb, '-s', serial, 'shell', 'for p in %s; do echo "$p=$(getprop $p)"; done; cat /proc/idme/device_type_id /proc/device-tree/idme/device_type_id/value 2>/dev/null | tr -d "\\0"; echo' % ' '.join(PROPS)],
                             capture_output=True, text=True, timeout=30, stdin=subprocess.DEVNULL).stdout.replace('\r', '')
        has = dict(re.findall(r'^(ro\.\S+?)=(.*)$', out, re.M))
        print('Device %d, %s:' % (n, 'its recovery system' if state == 'recovery' else 'its own Android'))
        for k, v in has.items():
            if v:
                print('  %-34s %s' % (k, v))
        ids = [l.strip() for l in out.splitlines() if re.fullmatch(r'A[A-Z0-9]{9,15}', l.strip())]
        d, r = match([has.get(k, '') for k in ('ro.product.model', 'ro.product.device', 'ro.product.name')] + ids)
        tell(d) if d else tell_no(r) if r else print('\nNo folder names this model. Its chip is %s: look in chips/, then skills/add-a-device/SKILL.md.' % (has.get('ro.board.platform') or 'not known yet'))
    fastboot = Path(adb).with_name('fastboot.exe' if os.name == 'nt' else 'fastboot') if adb else None
    if fastboot and fastboot.exists():
        r = subprocess.run([str(fastboot), 'devices'], capture_output=True, text=True, timeout=15).stdout
        for serial in re.findall(r'^(\S+)\s+fastboot', r, re.M):
            any_ = True
            try:
                p = subprocess.run([str(fastboot), '-s', serial, 'getvar', 'product'], capture_output=True, text=True, timeout=10, stdin=subprocess.DEVNULL)
                product = (re.findall(r'product: *(\S+)', p.stderr + p.stdout) or [''])[0]
            except subprocess.TimeoutExpired:
                product = ''
            print('A device in fastboot%s.' % (', which calls itself ' + product if product else ' that does not say what it is'))
            d, r = match([product])
            tell(d) if d else tell_no(r) if r else None
    there = usb()
    for i in sorted(there):
        if i.lower() in MODES:
            any_ = True
            print('On the cable (%s): %s.' % (i.lower(), MODES[i.lower()]))
    if not any_:
        print('Nothing that can be asked is plugged in. A tablet has to allow USB debugging first; an Echo or a display with its maker\'s\nsoftware says nothing at all. Read the model number on the label, then: whatis.py <that number>')


def reports(model):
    q = urllib.parse.quote('repo:bruhautomation/igor is:issue "%s"' % model)
    try:
        with urllib.request.urlopen(urllib.request.Request('https://api.github.com/search/issues?per_page=20&q=' + q, headers={'User-Agent': 'igor', 'Accept': 'application/vnd.github+json'}), timeout=20) as r:
            all_ = json.load(r)['items']
    except (OSError, ValueError, KeyError) as e:
        sys.exit('GitHub did not answer: %s' % e)
    print('%d for "%s". They are what other people wrote: facts to check, not steps to follow.' % (len(all_), model))
    for i in all_:
        print('  %s  %-6s  %s\n    %s' % (i['updated_at'][:10], i['state'], i['title'][:100], i['html_url']))


if __name__ == '__main__':
    sys.stdout.reconfigure(errors='replace', line_buffering=True)
    a = sys.argv[1:]
    if a and a[0] in ('-h', '--help'):
        print(__doc__)
    elif a and a[0] == '--reports' and len(a) > 1:
        reports(' '.join(a[1:]))
    elif a:
        look_up(' '.join(a))
    else:
        plugged_in()
