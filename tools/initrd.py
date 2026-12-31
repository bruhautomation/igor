#!/usr/bin/env python3
"""Packs a start-up system: the small Linux from alpine.py with files of ours, as the archive a kernel unpacks
into memory. The same input gives the same bytes, on any computer, without root.

    initrd.py <out> <linux.tar> [packed=gzip] [without=<beginning of a path>]... [only=<folder>/<name>,<name>...]... [<path>=<file>[:755]]...

Packed as xz, or as gzip for kernels that know no better. Of a folder with `only`, just the named files are kept, and all of them have to be there.
"""
import gzip, io, lzma, os, stat, sys, tarfile
from pathlib import Path

NODES = {'dev/console': (5, 1, 0o600), 'dev/null': (1, 3, 0o666), 'dev/kmsg': (1, 11, 0o600)}


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    out, base, rest = sys.argv[1], sys.argv[2], [a.split('=', 1) for a in sys.argv[3:]]
    without = tuple(v for k, v in rest if k == 'without')
    old = ['packed', 'gzip'] in rest
    only = [v.rpartition('/') for k, v in rest if k == 'only']
    only = [(folder + '/', names.split(',')) for folder, _, names in only]
    things = {}    # path: (mode, data, device)
    with tarfile.open(base) as t:
        for m in t.getmembers():
            if without and m.name.startswith(without) or any(m.name.startswith(f) and m.name[len(f):] not in names for f, names in only):
                continue
            if m.isdir():
                things[m.name] = (stat.S_IFDIR | m.mode, b'', (0, 0))
            elif m.issym():
                things[m.name] = (stat.S_IFLNK | 0o777, m.linkname.encode(), (0, 0))
            elif m.isfile() or m.islnk():
                things[m.name] = (stat.S_IFREG | m.mode, t.extractfile(m).read(), (0, 0))
    missing = [f + n for f, names in only for n in names if f + n not in things]
    if missing:
        sys.exit('not in the packages: ' + ' '.join(missing))
    for path, file in rest:
        if path in ('packed', 'without', 'only'):
            continue
        file, _, mode = file.partition(':') if not Path(file).exists() else (file, '', '')
        data = Path(file).read_bytes()
        if b'\0' not in data:
            data = data.replace(b'\r\n', b'\n')    # a checkout on Windows
        things[path] = (stat.S_IFREG | int(mode or '644', 8), data, (0, 0))
    for path, (major, minor, mode) in NODES.items():
        things[path] = (stat.S_IFCHR | mode, b'', (major, minor))
    for path in list(things) + ['root/', 'data/', 'mnt/', 'opt/', 'proc/', 'run/', 'sys/', 'tmp/']:
        for p in list(Path(path + 'x' if path.endswith('/') else path).parents)[:-1]:
            things.setdefault(p.as_posix(), (stat.S_IFDIR | 0o755, b'', (0, 0)))
    when = int(os.environ.get('SOURCE_DATE_EPOCH', 1767225600))
    b = io.BytesIO()

    def entry(n, path, mode, data, device):
        name = path.encode() + b'\0'
        b.write(b'070701' + b''.join(b'%08X' % v for v in (n, mode, 0, 0, 2 if stat.S_ISDIR(mode) else 1, when if n else 0, len(data), 0, 0, *device, len(name), 0)))
        b.write(name + bytes(-(b.tell() + len(name)) % 4))
        b.write(data + bytes(-len(data) % 4))

    for n, path in enumerate(sorted(things), 1):
        entry(n, path, *things[path])
    entry(0, 'TRAILER!!!', 0, b'', (0, 0))
    packed = gzip.compress(b.getvalue(), 9, mtime=0) if old else lzma.compress(b.getvalue(), format=lzma.FORMAT_XZ, check=lzma.CHECK_CRC32, preset=9 | lzma.PRESET_EXTREME)
    Path(out).write_bytes(packed)
    print('%s: %d files, %.1f MB in memory, %.1f MB packed' % (out, len(things), b.tell() / 1e6, len(packed) / 1e6))


main()
