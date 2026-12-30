#!/usr/bin/env python3
"""Puts OpenIgor in the place of TECHO5's program, in the root file system that TECHO5 makes for an Echo.

    image.py <its rootfs.tar.gz> <the igor folder> <version> <the device's name> <out.tar.gz>

What starts the hardware, joins the Wi-Fi, keeps two systems and goes back to the good one stays as it is.
"""
import gzip, io, os, sys, tarfile
from pathlib import Path

HERE = Path(__file__).parent
# Programs nothing of ours uses. Libraries stay: what stays may need them.
OUT = ('usr/local/bin/echod', 'usr/local/bin/tailscaled', 'usr/local/bin/fbprobe', 'usr/local/bin/panelprobe', 'usr/lib/libgallium', 'usr/lib/bluetooth/obexd', 'usr/local/bin/btbridge', 'usr/local/bin/ubiblock', 'usr/local/bin/techo5-', 'usr/local/lib/techo5',
       'usr/share/techo5', 'usr/bin/shairport-sync', 'etc/shairport-sync', 'usr/share/licenses/shairport-sync', 'usr/share/licenses/librespot',
       'usr/share/licenses/nqptp', 'usr/share/licenses/ffmpeg', 'usr/lib/bluetooth/bluetoothd', 'usr/bin/bluealsa', 'usr/bin/bluetoothctl', 'usr/bin/btmgmt',
       'usr/sbin/avahi-daemon', 'usr/sbin/dropbear', 'usr/bin/dropbearkey', 'usr/local/sbin/techo5-vendor-wake-adopt', 'etc/profile.d/techo5-banner.sh')
# slotctl takes a system for one of its own only if a file is there by the name of TECHO5's program, which is
# echod on the Dots and techo5 on the Shows.
STAND_IN = b'#!/bin/sh\n# slotctl looks for a file of this name. The program is /opt/igor/igord.\n[ "$1" = tools ] && exit 1\nexec /opt/igor/igord "$@"\n'


def change(text, *pairs):
    for a, b in pairs:
        if text.count(a) != 1:
            sys.exit('This is another version of the base than image.py knows: %r is there %d times' % (a, text.count(a)))
        text = text.replace(a, b)
    return text


def boot(text, name, program):
    if program == 'techo5':
        return text.replace('pidof techo5 ', 'pidof igord ')
    return change(text,
                  ('p1=$($BB pidof echod)', 'p1=$($BB pidof igord)'), ('p2=$($BB pidof echod)', 'p2=$($BB pidof igord)'),
                  ('echo "TECHO5" > $g/iManufacturer', 'echo "OpenIgor" > $g/iManufacturer'),
                  ('if [ $BOARD = radar ]; then echo "Echo 2 Linux"; else echo "Echo Dot 2 Linux"; fi > $g/iProduct', 'echo "%s" > $g/iProduct' % name),
                  ('\nadopt_vendor_wake\n', '\n'))


def shell(text, have):
    own = '#!/bin/busybox.static sh\n'
    assert text.startswith(own)
    return text if 'bin/busybox.static' in have else '#!/bin/sh\n' + text[len(own):]


def lines(text, start, new):
    """Replaces the line that begins so, or adds it."""
    return '\n'.join([l for l in text.rstrip('\n').split('\n') if not l.startswith(start)] + [new]) + '\n'


def main():
    base, igor, version, name, out = sys.argv[1:]
    when = int(os.environ.get('SOURCE_DATE_EPOCH', 1767225600))
    with tarfile.open(base, 'r:gz') as src:
        have = {m.name.removeprefix('./') for m in src}
    program = 'techo5' if 'usr/local/bin/techo5' in have else 'echod'
    BB = '' if program == 'techo5' else '$BB '
    edit = {
        'etc/techo5/boot.sh': lambda t: boot(t, name, program),
        'etc/techo5/shutdown.sh': lambda t: change(t, ('pid=$(%spidof %s)' % (BB, program), '[ -d /run/igor ] && KEEP_DIR=/data/igor sh /opt/igor/keep now /run/igor; echo off > /run/igor.on\npid=$(%spidof igord)' % BB),
                                                   ('%spidof %s >/dev/null' % (BB, program), BB + 'pidof igord >/dev/null')),
        'etc/passwd': lambda t: lines(t, 'igor:', 'igor:x:1000:1000:OpenIgor:/run/igor:/bin/sh'),
        # The kernel lets only this group open network connections.
        'etc/group': lambda t: lines(lines(t, 'igor:', 'igor:x:1000:'), 'inet:', 'inet:x:3003:igor'),
        'etc/techo5-release': lambda t: 'openigor %s, on %s' % (version, t),
        'etc/motd': lambda t: 'OpenIgor %s\n' % version,
        # The Dots' system has a shell of its own for what must run whatever happens; the Shows' has the usual one.
        'usr/local/sbin/techo5-run': lambda t: shell((HERE / 'run').read_text(), have),
        'usr/local/sbin/techo5-firewall': lambda t: (HERE / 'firewall').read_text(),
    }
    if program == 'techo5':
        # The kernel is TECHO5's, and only its own program can put a new one in place: the one that is there stays.
        edit['etc/techo5/device.conf'] = lambda t: change(t, ('KERNEL_UPDATE=1', 'KERNEL_UPDATE='), ('T5_PRODUCT="', 'T5_PRODUCT="OpenIgor, '))
    left = set(edit) - {'etc/motd'}
    with tarfile.open(base, 'r:gz') as src, open(out + '.new', 'wb') as raw, gzip.GzipFile('', 'wb', 9, raw, when) as z, \
            tarfile.open(fileobj=z, mode='w', format=tarfile.GNU_FORMAT) as dst:
        def add(path, data, mode=0o644):
            m = tarfile.TarInfo(path)
            m.size, m.mode, m.mtime = len(data), mode, when
            dst.addfile(m, io.BytesIO(data))

        def folder(path):
            m = tarfile.TarInfo(path)
            m.type, m.mode, m.mtime = tarfile.DIRTYPE, 0o755, when
            dst.addfile(m)

        dirs = set()
        for m in src.getmembers():
            path = m.name[2:] if m.name.startswith('./') else m.name
            if path.startswith('/') or '..' in path.split('/') or (m.islnk() and '..' in m.linkname.split('/')):
                sys.exit('%s would land outside' % m.name)
            if m.isdir():
                dirs.add(path.rstrip('/'))
            if path == 'usr/local/bin/' + program or path.startswith(OUT) or (m.islnk() and m.linkname.removeprefix('./').startswith(OUT)):
                continue
            if path in edit and m.isfile():
                data = edit[path](src.extractfile(m).read().decode()).encode()
                m.size, m.mtime = len(data), when
                dst.addfile(m, io.BytesIO(data))
                left.discard(path)
            else:
                dst.addfile(m, src.extractfile(m) if m.isfile() else None)
        for p in have & {'usr/local/sbin/techo5-run', 'usr/local/sbin/techo5-firewall'}:
            what = {'usr/local/sbin/techo5-run': shell((HERE / 'run').read_text(), have), 'usr/local/sbin/techo5-firewall': (HERE / 'firewall').read_text()}[p]
            if what.split()[0].removeprefix('#!/') not in have:
                sys.exit('%s needs %s, which the base does not have' % (p, what.split()[0][2:]))
        if left:
            sys.exit('The base has no ' + ', '.join(sorted(left)))
        add('usr/local/bin/' + program, STAND_IN, 0o755)
        if 'opt' not in dirs:
            folder('opt')
        folder('opt/igor')
        for p in sorted(Path(igor).rglob('*')):
            to = 'opt/igor/' + p.relative_to(igor).as_posix()
            if to.startswith('opt/igor/zoneinfo') and 'usr/share/zoneinfo' in dirs:
                continue
            if p.is_dir():
                folder(to)
            else:
                add(to, p.read_bytes(), 0o755 if os.access(p, os.X_OK) else 0o644)
        add('opt/igor/move-in', (HERE / 'move-in').read_bytes(), 0o755)
        for f in ('setup', 'install'):
            add('opt/igor/device/' + f, (HERE / f).read_bytes())
    os.replace(out + '.new', out)


main()
