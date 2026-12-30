#!/usr/bin/env python3
"""Trains wake words for the Igor page: leave it running on a PC, and press Train on that page.

    python3 tools/trainer.py http://homeassistant.local:8098 <the key the page shows>

It needs Linux, or Windows with WSL, and wakesmith (https://github.com/HuskerMinion/wakesmith), whose own instructions
say how to install it and get its data: about 60 GB, and a graphics card of NVIDIA's makes it much faster. wakesmith is
free for uses that are not commercial, and so is what it makes. OpenIgor does not contain it.

The recordings are fetched from the Igor page and stay in ~/.local/share/openigor-trainer. The model goes back to the
page, which gives it to every device. Nothing leaves the house. Stop it with Ctrl+C: a training that was cut short
goes on where it can the next time.
"""
import argparse, base64, io, json, os, pathlib, platform, re, shutil, socket, signal, subprocess, sys, threading, time
import urllib.error, urllib.parse, urllib.request, zipfile

HOME = pathlib.Path.home()
STAGES = {'generate': 'Making computer voices that say it', 'check-clips': 'Checking those voices', 'real': 'Preparing your recordings',
          'mww-features': 'Preparing the training', 'mww-train': 'Training', 'test': 'Trying it out', 'export': 'Finishing'}


class Gone(Exception):
    """The page has stopped this training."""


class App:
    def __init__(self, base, key):
        self.base, self.key = base.rstrip('/'), key

    def ask(self, path, body=None, seconds=30):
        q = urllib.request.Request(self.base + '/train/' + path, None if body is None else json.dumps(body).encode(),
                                   {'Authorization': 'Bearer ' + self.key, 'Content-Type': 'application/json'})
        try:
            with urllib.request.urlopen(q, timeout=seconds) as r:
                return r.read()
        except urllib.error.HTTPError as e:
            said = e.read().decode('utf-8', 'replace').strip()
            if e.code == 401:
                sys.exit(said)
            if e.code == 410:
                raise Gone from None
            raise OSError(said or str(e)) from None


def command(*what):
    at = shutil.which('wakesmith') or str(HOME / '.local/bin/wakesmith')
    return [at, *what]


def change(path, name, **to):
    """Sets values in one section of the project's file, and leaves the rest as it is."""
    lines, inside, left = path.read_text(encoding='utf-8').split('\n'), False, dict(to)
    for i, l in enumerate(lines):
        if l and not l[0].isspace():
            inside = l.startswith(name + ':')
        m = inside and re.match(r'  (\w+):', l)
        if m and m[1] in left:
            lines[i] = '  %s: %s' % (m[1], json.dumps(left.pop(m[1])))
    if left:
        raise OSError('this version of wakesmith has no setting %s.%s' % (name, next(iter(left))))
    path.write_text('\n'.join(lines), encoding='utf-8')


def train(app, id, phrase, keep, quick):
    if not re.fullmatch(r'[a-z0-9_]{1,40}', id):
        raise OSError('the page sent a name that cannot be used')
    here = keep / id
    shutil.rmtree(here / 'takes', ignore_errors=True)
    (here / 'takes').mkdir(parents=True)
    counts = {'phrase': 0, 'other': 0}
    with zipfile.ZipFile(io.BytesIO(app.ask('%s/takes.zip' % id, seconds=120))) as z:
        for n in z.namelist():
            m = re.fullmatch(r'(phrase|other)/([0-9a-z-]+\.wav|HELDOUT\.txt)', n)
            if m:
                (here / 'takes' / m[1]).mkdir(exist_ok=True)
                (here / 'takes' / n).write_bytes(z.read(n))
                counts[m[1]] += n.endswith('.wav')
    # A new name for it, so that a project of the owner's own is never touched.
    project = 'openigor_' + id
    data = pathlib.Path(os.environ.get('XDG_DATA_HOME') or HOME / '.local/share') / 'wakesmith' / 'projects' / project
    if not (data / 'project.yaml').exists():
        r = subprocess.run(command('new', phrase, '--name', project), capture_output=True, text=True)
        if r.returncode or not (data / 'project.yaml').exists():
            raise OSError('wakesmith could not begin: ' + (r.stdout + r.stderr).strip()[-250:])
    y = data / 'project.yaml'
    change(y, 'real', positives=str(here / 'takes/phrase') if counts['phrase'] else '', negatives=str(here / 'takes/other') if counts['other'] else '')
    # The devices listen with this front end, and with this kind of model only.
    change(y, 'microwakeword', enabled=True, frontend='zserge', **({'steps': 10000, 'finetune_steps': 0, 'candidates': 1} if quick else {'steps': 30000, 'finetune_steps': 10000, 'candidates': 3}))
    change(y, 'openwakeword', enabled=False)
    change(y, 'samples', **(dict(positive=6000, negative=6000, positive_test=300, negative_test=300, variety='standard') if quick else dict(positive=40000, negative=40000, variety='wide')))
    made = here / 'made'
    out = data / 'export' / 'microwakeword'
    began = time.time()
    run = subprocess.Popen(command('train', project, *(['--from', 'real'] if made.exists() and made.read_text() == ('quick' if quick else 'whole') else [])), stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                           text=True, errors='replace', start_new_session=True, env={**os.environ, 'TF_CPP_MIN_LOG_LEVEL': '2', 'PYTHONUNBUFFERED': '1'})
    last, stage = [], ['Starting']

    def read():
        for l in run.stdout:
            l = re.sub(r'\x1b\[[0-9;?]*[A-Za-z]', '', l).split('\r')[-1].strip()
            if l:
                last.append(l)
                del last[:-40]
                m = re.search(r'=== ([a-z-]+)$', l)
                if m and m[1] in STAGES:
                    stage[0] = STAGES[m[1]]
                if '%|' not in l:
                    print('   ', l[:160])

    t = threading.Thread(target=read, daemon=True)
    t.start()
    try:
        while run.poll() is None:
            m = int(time.time() - began) // 60
            try:
                app.ask(id + '/said', {'Said': '%s, %d minute%s so far.' % (stage[0], m, '' if m == 1 else 's')})
            except OSError:
                pass  # Home Assistant may start again meanwhile
            for _ in range(20):
                if run.poll() is not None:
                    break
                time.sleep(1)
    except BaseException:
        os.killpg(run.pid, signal.SIGTERM)
        raise
    t.join(5)
    model, how = sorted(out.glob('*.tflite')), sorted(p for p in out.glob('*.json'))
    if run.returncode or not model or not how or model[0].stat().st_mtime < began:
        raise OSError('; '.join(last[-3:])[-280:] or 'wakesmith ended without a model')
    made.write_text('quick' if quick else 'whole')
    body = {'Config': json.loads(how[0].read_text(encoding='utf-8')), 'Model': base64.b64encode(model[0].read_bytes()).decode()}
    for _ in range(60):
        try:
            return app.ask(id + '/model', body, 120)
        except OSError as e:
            print('The page did not take it yet:', e)
            time.sleep(30)
    raise OSError('the page could not be reached with the model')


def main():
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument('address')
    a.add_argument('key')
    a.add_argument('--name', default=platform.node() or 'A computer', help='what the page calls this computer')
    a.add_argument('--quick', action='store_true', help='a simpler model in a short time, to try a phrase out')
    a = a.parse_args()
    if os.name == 'nt':
        sys.exit('Run it inside WSL: the training tools need Linux.')
    if not os.path.exists(command()[0]):
        sys.exit('wakesmith is not installed. See the top of this file.')
    host = urllib.parse.urlsplit(a.address).hostname
    try:
        socket.getaddrinfo(host, None)
    except OSError:
        sys.exit('This computer cannot find %s. Use the numbers of its address instead, like http://192.168.1.10:8098' % host)
    app, keep, was = App(a.address, a.key), HOME / '.local/share/openigor-trainer', None
    print('Ready. Press Train on the Igor page, under Wake words.')
    while True:
        try:
            job = app.ask('next?' + urllib.parse.urlencode({'name': a.name}))
            was = None
            if job:
                job = json.loads(job)
                print('Training', job['phrase'])
                try:
                    train(app, job['id'], job['phrase'], keep, a.quick)
                    print('Done:', job['phrase'])
                except Gone:
                    print('It was stopped on the page.')
                except OSError as e:
                    print('It failed:', e)
                    app.ask(job['id'] + '/said', {'Said': str(e), 'Failed': True})
        except Gone:
            pass
        except OSError as e:
            if str(e) != was:
                was = str(e)
                print('The Igor page does not answer:', e)
        time.sleep(10)


if __name__ == '__main__':
    try:
        main()
    except KeyboardInterrupt:
        print()
