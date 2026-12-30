#!/usr/bin/env python3
"""Puts an OpenIgor image on an Echo that runs TECHO5's Linux or an older OpenIgor, over its USB console.

    install-echo.py <serial> <openigor-...-x.y.z.tar.gz>

It goes into the spare one of the two systems, and what runs now stays in the other. If OpenIgor does not
stay up for a minute and a half in two starts, the Echo goes back to what it had by itself. Its name, its
place in Home Assistant and its Wi-Fi are kept.
"""
import re, sys, time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from usbconsole import Console


def ask(serial, command, seconds=30):
    with Console(serial) as c:
        out, code = c.run(command, seconds)
    if code:
        sys.exit('This went wrong on the Echo: %s\n%s' % (command, out))
    return out.strip()


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    serial, image = sys.argv[1:]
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
    print('Copying')
    with Console(serial) as c:
        c.put(image, '/data/openigor.tar.gz')
    print('Unpacking, a minute or two')
    print(ask(serial, 'slotctl install /data/openigor.tar.gz; e=$?; rm -f /data/openigor.tar.gz; exit $e', 400))
    print('Restarting')
    try:
        with Console(serial) as c:
            c.run('sync; (sleep 1; reboot) > /dev/null 2>&1 &', 5)
    except (TimeoutError, OSError):
        pass
    time.sleep(45)
    end = time.time() + 420
    while time.time() < end:
        try:
            with Console(serial) as c:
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


main()
