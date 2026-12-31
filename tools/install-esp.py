#!/usr/bin/env python3
"""Puts Igor on a device with a microcontroller, over USB, and tells it the Wi-Fi network.

    install-esp.py ports
    install-esp.py which  --port COM5         its processor, and the names in its firmware
    install-esp.py backup --port COM5 --out folder           reads all of it, twice, and compares
    install-esp.py write  --port COM5 --backup folder igor-<id>.bin
    install-esp.py wifi   --port COM5 --name "My network"    asks for the password, or --password-file, or IGOR_WIFI_PASSWORD
    install-esp.py restore --port COM5 folder/flash-1.bin

Needs: pip install esptool pyserial. The password goes to the device and nowhere else: it is not printed.
"""

import argparse
import getpass
import hashlib
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import time


def esptool(port, *args, baud="921600"):
    subprocess.run([sys.executable, "-m", "esptool", "--port", port, "--baud", baud, *args], check=True)


def ports(_):
    from serial.tools import list_ports

    for p in list_ports.comports():
        usb = f"{p.vid:04x}:{p.pid:04x}" if p.vid else "-"
        print(f"{p.device}\t{usb}\t{p.description}")


def which(a):
    """A firmware names itself at its beginning; where one begins, the table at 0x8000 says. Igor also names its device."""
    with tempfile.TemporaryDirectory() as t:
        f = pathlib.Path(t) / "part"

        def read(at, size):
            r = subprocess.run([sys.executable, "-m", "esptool", "--port", a.port, "--baud", "921600", "read-flash", hex(at), hex(size), str(f)], capture_output=True, text=True)
            if r.returncode:
                sys.exit("It does not answer on that port.")
            return f.read_bytes(), r.stdout

        table, said = read(0x8000, 0xC00)
        chip = re.search(r"ESP32[\w-]*", said)
        names = []
        for n in range(0, len(table), 32):
            if table[n : n + 3] not in (b"\xaa\x50\x00",) or table[n + 3] == 0x20:  # programs only
                continue
            at = int.from_bytes(table[n + 4 : n + 8], "little")
            head = read(at, 0x1000)[0]
            if head[:1] != b"\xe9" or head[0x20:0x24] != b"\x32\x54\xcd\xab":
                continue
            names.append(head[0x50:0x70].split(b"\0")[0].decode(errors="replace"))
            if names[-1].startswith("igor") and (m := re.search(rb"OpenIgor\.[a-z0-9-]+", read(at, 0x20000)[0])):
                names[-1] = m.group(0).decode()
                break  # what the other half still holds is the firmware before it
    print("chip=" + (chip.group(0) if chip else ""))
    print("names=" + " ".join(names))


def digest(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def backup(a):
    a.out.mkdir(parents=True, exist_ok=True)
    sums = []
    for n in (1, 2):
        p = a.out / f"flash-{n}.bin"
        if p.exists():
            sys.exit(f"{p} is there already: take another folder")
        esptool(a.port, "read-flash", "0", "ALL", str(p))
        sums.append(digest(p))
    if sums[0] != sums[1]:
        sys.exit("The two copies differ. Try another cable or port, and write nothing until they agree.")
    (a.out / "sha256.txt").write_text(sums[0] + "\n")
    print("The copy is good:", sums[0])


def write(a):
    good = (a.backup / "sha256.txt").read_text().split()[0]
    if digest(a.backup / "flash-1.bin") != good:
        sys.exit("The copy in that folder is not whole. Take a new one first.")
    if a.image.read_bytes()[:1] != b"\xe9":
        sys.exit("That is no firmware for this kind of processor.")
    # What the old firmware kept would be read wrongly by the new one, so all of it goes.
    esptool(a.port, "erase-flash")
    esptool(a.port, "write-flash", "0x0", str(a.image))
    print("Written. It starts by itself; if not, unplug it and plug it in again.")


def restore(a):
    esptool(a.port, "write-flash", "0x0", str(a.image))


# Improv, https://www.improv-wifi.com/serial: a frame is a head, a version, a type, a length, the data and a sum.
STATE, ERROR, COMMAND, RESULT = 1, 2, 3, 4
ERRORS = {1: "it did not understand", 2: "it does not know that command", 3: "it could not join: is the password right, and is the network 2.4 GHz?"}


def frame(kind, data):
    b = b"IMPROV\x01" + bytes([kind, len(data)]) + data
    return b + bytes([sum(b) & 255, 10])


def frames(s, until):
    had = b""
    while time.time() < until:
        had += s.read(256)
        while (at := had.find(b"IMPROV\x01")) >= 0 and len(had) >= at + 10:
            n = had[at + 8]
            if len(had) < at + 10 + n:
                break
            if sum(had[at : at + 9 + n]) & 255 == had[at + 9 + n]:
                yield had[at + 7], had[at + 9 : at + 9 + n]
            had = had[at + 10 + n :]


def wifi(a):
    import serial

    word = a.password_file.read_text(encoding="utf-8").strip("\r\n") if a.password_file else os.environ.get("IGOR_WIFI_PASSWORD")
    if word is None:
        word = getpass.getpass("Password: ")
    name, word = a.name.encode(), word.encode()
    body = bytes([len(name)]) + name + bytes([len(word)]) + word
    s = serial.Serial()
    s.port, s.baudrate, s.timeout, s.dtr, s.rts = a.port, 115200, 0.1, False, False
    s.open()
    with s:
        end, asked = time.time() + 40, 0
        while asked == 0:  # it may still be starting
            if time.time() > end:
                sys.exit("It does not answer. Is Igor's firmware on it, and is no other program using the port?")
            s.write(frame(COMMAND, bytes([2, 0])))
            for kind, data in frames(s, time.time() + 1.5):
                if kind == STATE:
                    asked = data[0]
                    break
        s.write(frame(COMMAND, bytes([1, len(body)]) + body))
        for kind, data in frames(s, time.time() + 60):
            if kind == ERROR and data[0]:
                sys.exit("It did not work: " + ERRORS.get(data[0], f"error {data[0]}"))
            if kind == RESULT and data[0] == 1:
                print("It is on the network.")
                break
        else:
            sys.exit("It did not say whether it joined.")
        had, end = b"", time.time() + 20
        while time.time() < end:
            had += s.read(256)
            if (at := had.find(b"Its page is at ")) >= 0 and (stop := had.find(b"\n", at)) > 0:
                print(had[at:stop].split(b"\x1b")[0].decode(errors="replace").strip())
                return


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(required=True)
    sub.add_parser("ports").set_defaults(run=ports)
    for name, run in (("which", which), ("backup", backup), ("write", write), ("wifi", wifi), ("restore", restore)):
        q = sub.add_parser(name)
        q.add_argument("--port", required=True)
        q.set_defaults(run=run)
        if name == "backup":
            q.add_argument("--out", required=True, type=pathlib.Path)
        elif name == "write":
            q.add_argument("--backup", required=True, type=pathlib.Path, help="the folder that backup made")
            q.add_argument("image", type=pathlib.Path)
        elif name == "restore":
            q.add_argument("image", type=pathlib.Path)
        elif name == "wifi":
            q.add_argument("--name", required=True, help="the network's name")
            q.add_argument("--password-file", type=pathlib.Path)
    a = p.parse_args()
    a.run(a)


if __name__ == "__main__":
    main()
