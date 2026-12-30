#!/usr/bin/env python3
"""Puts what tools/build made on the tablet over USB. Its settings are kept.

    python devices/vizio-xr6m10/flash.py <serial> <folder with system.img and cache.img>

The tablet either runs OpenIgor already, or waits in lk2nd's fastboot. "fastboot" has to be on the path, or say
where it is with FASTBOOT. The serial is asked for so that nothing else on this computer can be hit.
"""
import hashlib, os, pathlib, subprocess, sys, time

if len(sys.argv) != 3:
    sys.exit(__doc__)
serial, folder = sys.argv[1], pathlib.Path(sys.argv[2]).resolve()
fastboot = os.environ.get("FASTBOOT", "fastboot")
console = pathlib.Path(__file__).resolve().parents[2] / "tools" / "usbconsole.py"

# lk2nd starts what the boot entry names, and stays in its fastboot when there is none. The new cache.img
# brings the entry back.
HIDE = """for d in /sys/class/block/mmcblk0p*; do grep -qx PARTNAME=cache $d/uevent && C=/dev/${d##*/}; done
mkdir -p /run/boot && mount -t ext4 $C /run/boot && mv /run/boot/extlinux/extlinux.conf /run/boot/extlinux/extlinux.off &&
sync && umount /run/boot && echo restarting && { (sleep 1; reboot -f) > /dev/null 2>&1 & }"""


def waiting():
    out = subprocess.run([fastboot, "devices"], capture_output=True, text=True).stdout
    return any(line.split()[:1] == [serial] for line in out.splitlines())


sums = dict(reversed(line.split()) for line in (folder / "sums").read_text().splitlines() if line.strip())
for name in ("system.img", "cache.img"):
    with open(folder / name, "rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != sums.get(name, sums.get("*" + name)):
            sys.exit(f"{name} is not what tools/build made")

if not waiting():
    print("restarting it into lk2nd's fastboot")
    subprocess.run([sys.executable, str(console), serial, "run", HIDE, "15"], check=True)
for _ in range(60):
    if waiting():
        break
    time.sleep(1)
else:
    sys.exit("it did not come up in fastboot")
for part in ("system", "cache"):   # always both: they belong together
    subprocess.run([fastboot, "-s", serial, "flash", part, str(folder / f"{part}.img")], check=True, timeout=180)
subprocess.run([fastboot, "-s", serial, "reboot"], check=True)
print("done: the clock appears after about 25 seconds")
