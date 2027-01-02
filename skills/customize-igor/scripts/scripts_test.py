#!/usr/bin/env python3
"""Tries the scripts on made-up folders, and on a device that is not there. python3 scripts_test.py"""
import contextlib
import hashlib
import http.server
import io
import json
import os
import shutil
import struct
import sys
import tempfile
import threading
import unittest
import zlib
from pathlib import Path

TMP = Path(tempfile.mkdtemp())
os.environ['IGOR_KEPT'] = str(TMP / 'kept' / 'devices.json')
sys.path.insert(0, str(Path(__file__).parent))
import igor  # noqa: E402
import tones  # noqa: E402


def png(path, w, h, more=b''):
    part = lambda k, b: struct.pack('>I', len(b)) + k + b + struct.pack('>I', zlib.crc32(k + b))
    path.write_bytes(b'\x89PNG\r\n\x1a\n' + part(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 0, 0, 0, 0)) + more + part(b'IDAT', zlib.compress(b'\0' * (w + 1) * h)) + part(b'IEND', b''))


def run(*args):
    out = io.StringIO()
    try:
        with contextlib.redirect_stdout(out):
            igor.main(list(args))
    except SystemExit as e:
        return out.getvalue() + str(e.code or ''), False
    return out.getvalue(), True


class Device(http.server.BaseHTTPRequestHandler):
    """Just enough of one."""
    set = {'home.style': 'clock', 'saver.kind': 'photos', 'saver.on': False, 'look.theme': 'none'}
    got = []

    def log_message(self, *a):
        pass

    def say(self, b, code=200, **h):
        self.send_response(code)
        for k, v in h.items():
            self.send_header(k.replace('_', '-'), v)
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        if self.headers['Cookie'] != 'igor=abc':
            return self.say(b'The code is needed.', 401)
        self.say(json.dumps({'name': 'Hall', 'model': 'Echo', 'version': '1', 'glass': [1280, 800], 'sounds': {}, 'groups': [{'settings': [{'key': k, 'value': v} for k, v in self.set.items()]}]}).encode())

    def do_POST(self):
        q = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        if self.headers['X-Igor'] != '1':
            return self.say(b'', 403)
        if self.path == '/api/enter':
            return self.say(b'', Set_Cookie='igor=abc; Path=/') if q['Code'] == '123456' else self.say(b'That is not the code.', 403)
        if self.headers['Cookie'] != 'igor=abc':
            return self.say(b'The code is needed.', 401)
        self.got.append((self.path, q))
        if self.path == '/api/set':
            self.set.update(q['Set'])
            return self.say(b'{}')
        self.say(b'')


class Scripts(unittest.TestCase):
    def make(self, name='good', **about):
        p = TMP / name
        shutil.rmtree(p, ignore_errors=True)
        p.mkdir()
        doc = {'igor': 1, 'name': 'Good', 'use': ['home'], 'parts': [{'kind': 'clock', 'at': [0, 0, 900, 300]}]}
        (p / 'face.json').write_text(json.dumps(doc))
        (p / 'about.json').write_text(json.dumps({'name': 'Good', 'by': 'Somebody', 'about': 'A clock.', 'license': 'CC0-1.0', **about}))
        png(p / 'screenshot.png', 1280, 800)
        return p

    def test_what_keeps_a_folder_out(self):
        self.assertEqual(igor.problems(self.make()), [])
        for want, do in {
            'there is no screenshot': lambda p: (p / 'screenshot.png').unlink(),
            '100 by 80': lambda p: png(p / 'screenshot.png', 100, 80),
            'hidden details': lambda p: png(p / 'screenshot.png', 1280, 800, struct.pack('>I', 0) + b'eXIf' + bytes(4)),
            'is no PNG': lambda p: (p / 'screenshot.png').write_bytes(b'nothing'),
            'do not belong here': lambda p: (p / 'run.sh').write_text('x'),
            'network address': lambda p: (p / 'note.txt').write_text('it is at 192.168' + '.1.20'),
            'e-mail': lambda p: (p / 'note.txt').write_text('me' + '@home.net'),
            'whose font': lambda p: (p / 'a.ttf').write_bytes(b'x'),
            'no folders': lambda p: (p / 'more').mkdir(),
            'is called': lambda p: (p / 'about.json').write_text(json.dumps({'name': 'Other', 'by': 'S', 'about': 'A', 'license': 'CC0-1.0'})),
            'about.json is missing': lambda p: (p / 'about.json').unlink(),
        }.items():
            p = self.make('bad')
            do(p)
            self.assertIn(want, '\n'.join(igor.problems(p)))
        self.assertIn('license', '\n'.join(igor.problems(self.make(license='mine'))))
        out, ok = run('share', str(self.make('bad', by='')))
        self.assertFalse(ok)
        self.assertNotIn('github.com', out)

    def test_device(self):
        s = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Device)
        threading.Thread(target=s.serve_forever, daemon=True).start()
        at = '127.0.0.1:%d' % s.server_port
        self.assertIn('Sign in', run('list')[0])
        self.assertIn('not the code', run('login', at, '--code', '000000')[0])
        self.assertIn('Hall', run('login', f'http://{at}/', '--code', '123 456')[0])
        if os.name == 'posix':
            self.assertEqual(igor.KEPT.stat().st_mode & 0o77, 0)
        p = self.make()
        out, ok = run('use', str(p))
        self.assertTrue(ok, out)
        self.assertEqual(Device.got[0][1]['id'], 'own-good')
        self.assertEqual((Device.set['home.style'], Device.set['saver.kind']), ('own-good', 'photos'))
        self.assertIn('can be used for', run('use', str(p), '--saver')[0])
        run('undo')
        self.assertEqual(Device.set['home.style'], 'clock')
        self.assertIn('nothing to undo', run('undo')[0])
        s.shutdown()

    def test_tones(self):
        self.assertAlmostEqual(tones.pitch('A4'), 440)
        self.assertAlmostEqual(tones.pitch('Bb3'), 233.08, 1)
        f = TMP / 'a.wav'
        tones.write(f, tones.make('E6 0 .2, B6 .1 .2', 'glass', .5))
        b = f.read_bytes()
        self.assertEqual((b[:4], b[8:16], len(b)), (b'RIFF', b'WAVEfmt ', 44 + 48000))

    def test_gallery(self):
        ids = [p.name for k in igor.KINDS for p in igor.items(k)]
        self.assertEqual(len(ids), len(set(ids)), 'an id is there twice, and igor.py could not tell them apart')
        for p, t in igor.pages().items():
            self.assertIn('screenshot', t, p)

    def test_what_comes_with_igor(self):
        all_ = json.loads((igor.GALLERY / 'index.json').read_text())['items']
        by = {(x['kind'], x['id']): x for x in all_}
        for k in igor.KINDS:
            for p in igor.items(k):
                x = by[k, p.name]
                self.assertEqual(bool(igor.comes(p)), 'set' in x, p)
                for n, f in x['files'].items():
                    self.assertEqual(hashlib.sha256((p / n).read_bytes()).hexdigest(), f['sum'], p / n)
        self.assertEqual(by['face', 'clock']['set']['home.style'], 'clock')


if __name__ == '__main__':
    try:
        unittest.main()
    finally:
        shutil.rmtree(TMP, ignore_errors=True)
