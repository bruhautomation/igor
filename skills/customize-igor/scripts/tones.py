#!/usr/bin/env python3
"""Makes a sound for Igor out of notes, with nothing but Python. What it makes is yours to share.

tones.py bell.wav "C6 0 1.2, E6 0.12 1.2, G6 0.24 1.6"     each: note, when it begins, how long it sounds (seconds)
tones.py hum.wav  "A3 0 2 0.5" --voice soft               a fourth number is how loud, 0 to 1
tones.py timer.wav "G5 0 .5, D6 .25 .8" --length 2        silence up to 2 seconds, for a sound that repeats

Voices: bell, soft, wood, glass, buzz."""
import argparse
import array
import math
import re
import struct
import sys

RATE = 48000
VOICES = {  # the parts of a tone: how many times its pitch, how loud, how fast it fades; and how long it takes to begin
    "bell": ([(1, 1, 3), (2.01, .5, 5), (3.02, .25, 8), (4.2, .12, 12)], .003),
    "soft": ([(1, 1, 2.2), (2, .18, 4)], .04),
    "wood": ([(1, 1, 16), (3.9, .35, 40), (9.2, .1, 70)], .001),
    "glass": ([(1, 1, 4), (2.76, .35, 7), (5.4, .2, 12), (8.9, .08, 20)], .002),
    "buzz": ([(1, 1, 3), (3, .33, 3), (5, .2, 3), (7, .14, 3)], .005),
}


def pitch(note):
    m = re.fullmatch(r"([A-Ga-g])([#b]?)(\d)", note)
    if not m:
        try:
            return float(note)  # in Hertz
        except ValueError:
            sys.exit(f"{note} is not a note: write C5, F#4, Bb3, or a number of Hertz")
    n = "C D EF G A B".index(m[1].upper()) + {"#": 1, "b": -1, "": 0}[m[2]] + 12 * (int(m[3]) + 1)
    return 440 * 2 ** ((n - 69) / 12)


def make(notes, voice="bell", length=0.0, loud=.6):
    parts, begins = VOICES[voice]
    all_ = []
    for one in notes.split(","):
        w = one.split()
        if len(w) not in (3, 4):
            sys.exit(f"'{one.strip()}' is not a note, its begin and its length")
        all_.append((pitch(w[0]), float(w[1]), float(w[2]), float(w[3]) if len(w) > 3 else 1))
    n = int(max(length, max(a + b for _, a, b, _ in all_)) * RATE)
    if not 0 < n <= 30 * RATE:
        sys.exit("a sound is up to 30 seconds long")
    out = [0.0] * n
    for hz, start, long, gain in all_:
        at, m = int(start * RATE), int(long * RATE)
        for k, amp, fade in parts:
            if hz * k > RATE * .45:
                continue
            w = 2 * math.pi * hz * k / RATE
            for i in range(min(m, n - at)):
                t = i / RATE
                out[at + i] += gain * amp * math.exp(-fade * t) * min(1, t / begins, (long - t) / .02) * math.sin(w * i)
    top = max(map(abs, out)) or 1
    return array.array("h", (int(v / top * loud * 32767) for v in out))


def write(path, samples):
    if sys.byteorder == "big":
        samples.byteswap()
    b = samples.tobytes()
    with open(path, "wb") as f:
        f.write(b"RIFF" + struct.pack("<I", 36 + len(b)) + b"WAVEfmt " + struct.pack("<IHHIIHH", 16, 1, 1, RATE, RATE * 2, 2, 16) + b"data" + struct.pack("<I", len(b)) + b)


if __name__ == "__main__":
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument("file")
    a.add_argument("notes")
    a.add_argument("--voice", choices=VOICES, default="bell")
    a.add_argument("--length", type=float, default=0)
    a.add_argument("--loud", type=float, default=.6, help="0 to 1")
    a = a.parse_args()
    write(a.file, make(a.notes, a.voice, a.length, min(max(a.loud, .05), .95)))
    print(a.file)
