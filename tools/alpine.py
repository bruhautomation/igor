#!/usr/bin/env python3
"""Puts together a small Linux from Alpine's packages, for any processor, on any computer, without root.

    alpine.py <processor: armv7 or aarch64> <out.tar> <package>...

It takes what the packages need as well. Alpine's list of packages is signed; the keys are in base/alpine-keys,
and every package must be the one in the list. Nothing in a package is run. ALPINE is the branch, ALPINE_CACHE
where downloads stay.
"""
import base64, hashlib, io, os, re, sys, tarfile, urllib.request, zlib
from pathlib import Path

BRANCH = os.environ.get('ALPINE', 'v3.25')
MIRROR = os.environ.get('ALPINE_MIRROR', 'https://dl-cdn.alpinelinux.org/alpine')
CACHE = Path(os.environ.get('ALPINE_CACHE', Path.home() / '.cache' / 'igor-alpine'))
KEYS = Path(__file__).resolve().parent.parent / 'base' / 'alpine-keys'


def fetch(url, keep=None):
    if keep and keep.is_file():
        return keep.read_bytes()
    with urllib.request.urlopen(url, timeout=60) as r:
        data = r.read()
    if keep:
        keep.parent.mkdir(parents=True, exist_ok=True)
        keep.with_suffix('.new').write_bytes(data)
        os.replace(keep.with_suffix('.new'), keep)
    return data


def streams(data):
    """The gzip streams a file is made of: each as it is, and unpacked."""
    while data:
        z = zlib.decompressobj(31)
        out = z.decompress(data)
        size = len(data) - len(z.unused_data)
        yield data[:size], out
        data = z.unused_data


def der(b, at=0):
    """One value of a public key file: what it holds, and where the next begins."""
    n, at = b[at + 1], at + 2
    if n & 0x80:
        k = n & 0x7f
        n, at = int.from_bytes(b[at:at + k], 'big'), at + k
    return b[at:at + n], at + n


def signed(name, signature, data):
    """Whether data has a signature by one of Alpine's keys (RSA, PKCS #1 1.5)."""
    m = re.fullmatch(r'\.SIGN\.(RSA|RSA256)\..*-([0-9a-f]{8})\.rsa\.pub', name)
    key = m and KEYS / (m.group(2) + '.pub')
    if not key or not key.is_file():
        return False
    text = ''.join(l for l in key.read_text().split('\n') if '-----' not in l)
    whole, _ = der(base64.b64decode(text))
    _, at = der(whole)
    numbers, _ = der(der(whole, at)[0][1:])
    n, at = der(numbers)
    e, _ = der(numbers, at)
    n, e, size = int.from_bytes(n, 'big'), int.from_bytes(e, 'big'), len(n.lstrip(b'\0'))
    kind, about = (hashlib.sha1, '3021300906052b0e03021a05000414') if m.group(1) == 'RSA' else (hashlib.sha256, '3031300d060960864801650304020105000420')
    end = bytes.fromhex(about) + kind(data).digest()
    return pow(int.from_bytes(signature, 'big'), e, n).to_bytes(size, 'big') == b'\0\1' + b'\xff' * (size - len(end) - 3) + b'\0' + end


def index(arch, repo):
    data = fetch('%s/%s/%s/%s/APKINDEX.tar.gz' % (MIRROR, BRANCH, repo, arch))
    first, unpacked = next(streams(data))
    with tarfile.open(fileobj=io.BytesIO(unpacked + bytes(1024))) as t:
        m = t.getmembers()[0]
        if not signed(m.name, t.extractfile(m).read(), data[len(first):]):
            sys.exit("Alpine's list of packages is not signed with a key we know")
    with tarfile.open(fileobj=io.BytesIO(data[len(first):])) as t:
        text = t.extractfile('APKINDEX').read().decode()
    for block in text.strip().split('\n\n'):
        p = dict(l.split(':', 1) for l in block.split('\n'))
        p['repo'] = repo
        yield p


def choose(packages, wanted):
    by_name, by_what = {}, {}
    for p in packages:
        by_name[p['P']] = p
        for w in p.get('p', '').split():
            by_what.setdefault(w.split('=')[0], []).append(p)
    out, todo = {}, list(wanted)
    while todo:
        w = re.split('[<>=~]', todo.pop(0))[0]
        if w.startswith('!') or w.startswith('/') or any(w == q or q in [x['P'] for x in by_what.get(w, [])] for q in out):
            continue
        p = by_name.get(w) or max(by_what.get(w, []), key=lambda x: int(x.get('k', 0)), default=None)
        if not p:
            sys.exit('Alpine has no ' + w)
        out[p['P']] = p
        todo += p.get('D', '').split()
    return out


def contents(p, arch):
    name = '%s-%s.apk' % (p['P'], p['V'])
    data = fetch('%s/%s/%s/%s/%s' % (MIRROR, BRANCH, p['repo'], arch, name), CACHE / BRANCH / arch / name)
    parts = list(streams(data))
    # The signed list names the middle part, and that one names the last.
    if 'Q1' + base64.b64encode(hashlib.sha1(parts[1][0]).digest()).decode() != p['C'] or \
            re.search(rb'datahash = (\w+)', parts[1][1]).group(1).decode() != hashlib.sha256(data[len(parts[0][0]) + len(parts[1][0]):]).hexdigest():
        (CACHE / BRANCH / arch / name).unlink()
        sys.exit(name + ' is not the package in the list')
    return tarfile.open(fileobj=io.BytesIO(b''.join(o for _, o in parts[2:])))


def main():
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    arch, out, wanted = sys.argv[1], sys.argv[2], sys.argv[3:]
    when = int(os.environ.get('SOURCE_DATE_EPOCH', 1767225600))
    chosen = choose([p for r in ('main', 'community') for p in index(arch, r)], wanted)
    entries = {}
    for p in chosen.values():
        with contents(p, arch) as t:
            for m in t.getmembers():
                path = m.name.removeprefix('./').rstrip('/')
                if path.startswith('/') or '..' in path.split('/'):
                    sys.exit('%s would land outside' % m.name)
                if path and (path not in entries or not m.isdir()):
                    m.name, m.mtime, m.pax_headers = path, when, {}
                    entries[path] = (m, t.extractfile(m).read() if m.isfile() else None)
    listing = ''.join('%s %s %s\n' % (n, p['V'], p.get('L', '')) for n, p in sorted(chosen.items())).encode()
    m = tarfile.TarInfo('etc/packages')
    m.size, m.mtime = len(listing), when
    entries['etc/packages'] = (m, listing)
    with tarfile.open(out, 'w', format=tarfile.GNU_FORMAT) as t:
        for path in sorted(entries):
            m, data = entries[path]
            t.addfile(m, io.BytesIO(data) if data is not None else None)
    print('%s: %s' % (out, ', '.join(sorted(chosen))))


if __name__ == '__main__':
    main()
