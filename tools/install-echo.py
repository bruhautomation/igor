#!/usr/bin/env python3
"""Puts an OpenIgor image on an Echo that runs TECHO5's Linux or an older OpenIgor, over its USB console, or
over Wi-Fi when it runs TECHO5.

    install-echo.py <serial> <openigor-...-x.y.z.tar.gz>
    install-echo.py wifi:<address> <openigor-...-x.y.z.tar.gz> [private key]

For Wi-Fi, let this computer in first, in Home Assistant: run the action esphome.<name>_ssh_keys with your
public key, then turn on the Echo's SSH switch.

It goes into the spare one of the two systems, and what runs now stays in the other. If OpenIgor does not
stay up for a while (a minute and a half on a Dot, five on a Show) in two or three starts, the Echo goes back to what it had by itself. Its name, its
place in Home Assistant and its Wi-Fi are kept.
"""
import hashlib, re, shlex, subprocess, sys, time, urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))


class Wifi:
    """The same as a usbconsole.Console, over TECHO5's SSH."""
    key = None

    def __init__(self, address):
        if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9.:-]*', address):
            sys.exit('%s is not an address' % address)
        self.ssh = ['ssh', '-o', 'BatchMode=yes', '-o', 'LogLevel=ERROR', '-o', 'ConnectTimeout=8', '-o', 'StrictHostKeyChecking=accept-new']
        self.ssh += (['-i', self.key, '-o', 'IdentitiesOnly=yes'] if self.key else []) + ['root@' + address]

    def __enter__(self):
        return self

    def __exit__(self, *_):
        pass

    def run(self, command, seconds=30):
        try:
            # Not every Echo lets a command from outside find its own tools.
            r = subprocess.run(self.ssh + ['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin; ' + command], stdin=subprocess.DEVNULL, capture_output=True, timeout=seconds)
        except subprocess.TimeoutExpired:
            raise TimeoutError
        if r.returncode == 255:
            raise OSError(r.stderr.decode('utf-8', 'replace').strip() or 'it does not let us in')
        return (r.stdout + r.stderr).decode('utf-8', 'replace'), r.returncode

    def put(self, file, there):
        with open(file, 'rb') as f:
            subprocess.run(self.ssh + ['cat > ' + shlex.quote(there)], stdin=f, check=True, timeout=900)
        with open(file, 'rb') as f:
            want = hashlib.file_digest(f, 'sha256').hexdigest()
        if want not in self.run('sha256sum ' + shlex.quote(there), 60)[0]:
            sys.exit('It did not arrive whole. Try again')


def reach(serial):
    if serial.startswith('wifi:'):
        return Wifi(serial[5:])
    from usbconsole import Console
    return Console(serial)


def ask(serial, command, seconds=30):
    try:
        c = reach(serial)
        with c:
            return tell(c, command, seconds)
    except OSError as e:
        sys.exit('It cannot be reached: %s' % e)


def tell(c, command, seconds):
    out, code = c.run(command, seconds)
    if code:
        sys.exit('This went wrong on the Echo: %s\n%s' % (command, out))
    return out.strip()


def main():
    if len(sys.argv) != 3 and not (len(sys.argv) == 4 and sys.argv[1].startswith('wifi:')):
        sys.exit(__doc__)
    serial, image = sys.argv[1:3]
    Wifi.key = sys.argv[3] if len(sys.argv) == 4 else None
    m = re.match(r'openigor-(.+)-(\d+\.\d+\.\d+.*)\.tar\.gz$', Path(image).name)
    about = Path(__file__).parent.parent / 'devices' / (m.group(1) if m else '?') / 'device.yaml'
    if not about.is_file():
        sys.exit('%s is not the name of an image for a device that is known here' % Path(image).name)
    want = re.search(r'known_as: \{ file: (\S+), is: (\S+) \}', about.read_text(encoding='utf-8'))
    got = ask(serial, "tr -d '\\000\\n' < %s" % want.group(1))
    if got != want.group(2):
        sys.exit('This is another device (%s) than the image is for (%s)' % (got, want.group(2)))
    print('Now on it: ' + ask(serial, 'cat /etc/techo5-release'))
    room = int(ask(serial, "df -k /data | awk 'END{print $(NF-2)}'"))
    if room * 1024 < 2 * Path(image).stat().st_size:
        sys.exit('There is not enough room on /data')
    # How long it has to run before the Echo keeps it: a minute and a half on the Dots, five minutes on the Shows.
    settle = ask(serial, "sed -n 's/^TRIAL_SETTLE=[^0-9]*\\([0-9]*\\).*/\\1/p' /etc/techo5/boot.sh | tail -n 1")
    settle = int(settle) if settle.isdigit() else 90
    print('Copying')
    with reach(serial) as c:
        c.put(image, '/data/openigor.tar.gz')
    print('Unpacking, a minute or two')
    print(ask(serial, 'slotctl install /data/openigor.tar.gz; e=$?; rm -f /data/openigor.tar.gz; exit $e', 400))
    print('Restarting')
    try:
        with reach(serial) as c:
            c.run('sync; (sleep 1; reboot) > /dev/null 2>&1 &', 5)
    except (TimeoutError, OSError):
        pass
    time.sleep(45)
    if serial.startswith('wifi:'):
        return watch(serial, settle)
    end = time.time() + 330 + settle
    while time.time() < end:
        try:
            with reach(serial) as c:
                now, _ = c.run('cat /etc/techo5-release; cat /store/techo5/slots/$(cat /run/techo5/slot).state; pidof igord', 10)
            line = now.strip().split('\n')
            if line[0].startswith('openigor') and 'trial' not in now and len(line) == 3:
                print('It runs, and is here to stay: ' + line[0])
                return
            if not line[0].startswith('openigor') and line[0]:
                sys.exit('The Echo went back to what it had: %s. /data/techo5-linux and dmesg may say why' % line[0])
        except (SystemExit, TimeoutError, OSError) as e:
            if 'went back' in str(e):
                raise
        time.sleep(10)
    sys.exit('It did not come back in time. Look with usbconsole.py; power it off and on if it does not answer')


def watch(serial, settle):
    """OpenIgor has no SSH, so what can be seen is its web page. It is here to stay once it ran for so long."""
    end, since = time.time() + 330 + settle, None
    while time.time() < end:
        try:
            page = urllib.request.urlopen('http://%s/' % serial[5:], timeout=5).read(20000)
        except OSError:
            page = b''
        if b'OpenIgor' in page:
            since = since or time.time()
            if time.time() - since > settle + 30:
                print('It runs, and is here to stay')
                return
        else:
            since = None
            try:
                now = Wifi(serial[5:]).run('cat /etc/techo5-release', 15)[0].strip()
                if now and not now.startswith('openigor'):
                    sys.exit('The Echo went back to what it had: %s' % now)
            except (OSError, TimeoutError):
                pass
        time.sleep(5)
    sys.exit('It did not come back in time. Power it off and on if it does not answer')


main()
