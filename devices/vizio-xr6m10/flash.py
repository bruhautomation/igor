#!/usr/bin/env python3
"""Puts what tools/build made on the tablet over USB. Its settings are kept.

    python devices/vizio-xr6m10/flash.py <serial> <folder with system.img and cache.img>

The tablet either runs OpenIgor already, or waits in lk2nd's fastboot. "fastboot" has to be on the path, or say
where it is with FASTBOOT. The serial is asked for so that nothing else on this computer can be hit.
"""
import glob, hashlib, os, pathlib, shutil, subprocess, sys, time

if len(sys.argv) != 3:
    sys.exit(__doc__)
serial, folder = sys.argv[1], pathlib.Path(sys.argv[2]).resolve()
fastboot = os.environ.get("FASTBOOT", "fastboot")
if not shutil.which(fastboot):
    sys.exit("fastboot is not here: install Android's platform tools, or set FASTBOOT to where it is")

# lk2nd starts what the boot entry names, and stays in its fastboot when there is none. The new cache.img
# brings the entry back. This goes over the tablet's USB console, which is a serial port.
HIDE = ("for d in /sys/class/block/mmcblk0p*; do grep -qx PARTNAME=cache $d/uevent && C=/dev/${d##*/}; done; "
        "mkdir -p /run/boot && mount -t ext4 $C /run/boot && "
        "mv /run/boot/extlinux/extlinux.conf /run/boot/extlinux/extlinux.off; sync; umount /run/boot && reboot -f")
WINDOWS = r"""$p = @(Get-PnpDevice -PresentOnly -Class Ports | Where-Object { $_.FriendlyName -match '\(COM\d+\)' -and
  (Get-PnpDeviceProperty -InstanceId $_.InstanceId -KeyName DEVPKEY_Device_Parent).Data -like ('*\' + $env:SERIAL) })
if ($p.Count -ne 1) { exit 2 }
$null = $p[0].FriendlyName -match '\((COM\d+)\)'; $c = New-Object System.IO.Ports.SerialPort $Matches[1], 115200
$c.DtrEnable = $true; $c.Open(); $c.Write([string][char]3 + "`n"); Start-Sleep -Milliseconds 400
$c.Write($env:LINE + "`n"); Start-Sleep 2; $c.Close()"""


def hide():
    if os.name == "nt":
        return subprocess.run(["powershell", "-NoProfile", "-Command", WINDOWS], env={**os.environ, "SERIAL": serial, "LINE": HIDE}).returncode == 0
    ports = glob.glob(f"/dev/serial/by-id/*{glob.escape(serial)}*")
    if len(ports) != 1:
        return False
    subprocess.run(["stty", "-F", ports[0], "115200", "raw", "-echo"], check=True)
    with open(ports[0], "wb", buffering=0) as f:
        f.write(b"\x03\n")
        time.sleep(0.4)
        f.write(HIDE.encode() + b"\n")
        time.sleep(2)
    return True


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
    if not hide():
        sys.exit(f"no tablet with the serial {serial} is on USB")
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
