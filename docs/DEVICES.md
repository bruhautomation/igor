# Devices

What Igor runs on, what is prepared for whoever has one, and what cannot be done now. `python skills/add-a-device/scripts/whatis.py`
reads this file, so a plugged-in device that cannot be done is recognized and the person is told kindly.

A word on how this was chosen. The devices here are the ones people most often already own and ask to reuse for Home Assistant:
old Echos and Echo Shows, Fire tablets, the Google-and-Lenovo smart displays, cheap wall panels, and the small voice boxes. The pick
weighs how many are out there against whether Igor can realistically run on one: a device is only prepared when somebody has shown a
safe way onto it and its parts are understood. Demand was read from the Home Assistant community's own long-running threads (the
ThinkSmart View, the Fire tablets and the smart clocks each have threads in the hundreds of posts); the ways in were checked against the
people who found them. Everything in the device folders is marked *reported* or *unknown*: **nobody has yet run Igor on any device in the
"prepared" list.**

## Runs on it now

These have been started on real hardware. Their folders carry the proof.

| Device | Chip | Folder |
|---|---|---|
| Amazon Echo Dot, 2nd generation | mt8163 | `devices/amazon-biscuit` |
| Amazon Echo, 2nd generation | mt8163 | `devices/amazon-radar` |
| Amazon Echo Show 8, 2nd generation (2021) | mt8183 | `devices/amazon-athena` |
| Vizio XR6M10 remote | msm8916 | `devices/vizio-xr6m10` |
| Lenovo Tab M10 FHD Plus, 2nd generation (TB-X606F) | mt6765 | `devices/lenovo-tb-x606f` |
| Home Assistant Voice Preview Edition | esp32s3 | `devices/nabucasa-voice-pe` |

The Echo Dot 3 (`devices/amazon-crumpet`) is prepared and was rehearsed without a device; it is in the list below.

## Prepared: a head start for whoever has one

Facts gathered and put in order, so the first person does not begin at zero. **Not tested.** Each links its folder; read the folder's
`notes.md` before touching a device.

### Amazon Echos and Echo Shows

| Device | Label | Chip | The way in | Folder |
|---|---|---|---|---|
| Echo Show 5, 1st gen (2019) | H23K37 | mt8163 | amonet 2, over USB, no opening | `devices/amazon-checkers` |
| Echo Show 5, 2nd gen (2021) | C76N8S | mt8163 | amonet 2, over USB, no opening | `devices/amazon-cronos` |
| Echo Show 8, 1st gen (2019) | C7H6N3 | mt8163 | amonet 2, over USB, no opening | `devices/amazon-crown` |
| Echo Spot, 1st gen (2017) | VN94DQ | mt8163 | amonet 2, over USB, no opening | `devices/amazon-rook` |
| Echo Dot, 3rd gen (2018) | D9N29T | mt8516 | bootROM, pads inside (soldering or spring pins) | `devices/amazon-donut` |
| Echo Dot, 3rd gen (2019) | C78MP8 | mt8516 | bootROM, pads inside | `devices/amazon-crumpet` |
| Echo Dot, 4th gen (2020) | B7W64E | mt8512 | bootROM, pads inside (cover the 12 V pad) | `devices/amazon-brownie` |
| Echo Dot, 5th gen (2022) | C2N6L4 | mt8519 | bootROM, pads inside | `devices/amazon-cannoli` |

The Show 5s and the Show 8 share the Echo Dot 2's chip, so Igor's radios and sound carry over; the screen and touch are the new work.
The Dots have no screen. The Dot 4 and Dot 5 are the most-owned of all (the Dot 4 is named often in demand threads, the Dot 5 is a top download),
but their chips (mt8512, mt8519) are new to Igor, so they cost a chip port that the mt8516 Dots and mt8163 Shows do not. **Most promising:** the
three Shows, because they add a screen to a chip Igor already drives.

### Fire tablets

| Device | Label | Chip | The way in | Folder |
|---|---|---|---|---|
| Fire HD 8 (2017) | KFDOWI | mt8163 | amonet, over USB, no opening | `devices/amazon-douglas` |
| Fire HD 8 (2018) | KFKAWI | mt8163 | amonet, over USB, no opening | `devices/amazon-karnak` |
| Fire 7 (2019) | KFMUWI | mt8163 | amonet, over USB, no opening (1 GB only) | `devices/amazon-mustang` |
| Fire HD 10 (2021) | KFTRWI / KFTRPWI | mt8183 | a 2026 root + amonet; **bricks some units** | `devices/amazon-trona` |

The MT8163 Fires share the Echo Dot 2's chip but run a newer 4.9 kernel, where **sound is the open question** (ALSA or the closed
`/dev/eac`): panel first, voice only once sound is solved. The Fire HD 8 2016 (`KFGIWI`) is a near-identical sibling of douglas and
karnak, prepared only by extension. **Most promising:** the Fire HD 10 2021 — it is the MT8183 of the Echo Show 8 (2021), so Igor's own
kernel with working sound is the head start, and it has a 1080p screen and two microphones. Its unlock bricks some units for good,
though, so it is the riskiest to try.

### Smart displays, clocks and wall panels

| Device | Label | Chip | The way in | Folder |
|---|---|---|---|---|
| Lenovo ThinkSmart View | CD-18781Y | msm8953 | emergency mode + lk2nd, no opening | `devices/lenovo-cd-18781y` |
| Lenovo Smart Display 8 | SD-8501F | msm8953 | unlock verified start, no opening | `devices/lenovo-sd-8501f` |
| Lenovo Smart Clock, 1st gen | CD-24501F | mt8167 | bootROM + a leaked key, USB-A to USB-A cable | `devices/lenovo-cd-24501f` |
| Sonoff NSPanel Pro 86 | — | px30 | developer mode + ADB, over the network | `devices/sonoff-nspanel-pro` |

**Most promising of all the prepared devices: the Lenovo ThinkSmart View.** It has by far the strongest Home Assistant following, a
current Linux already carries a board file for it, several systems run on it, and there is no risky bootloader unlock. Its chip (msm8953)
is new to Igor but well supported upstream. The Smart Display 8 is its close relative and shares the work.

### Small voice hardware

| Device | Chip | The way in | Folder |
|---|---|---|---|
| Espressif ESP32-S3-BOX-3 | esp32s3 | USB, like the Voice PE | `devices/espressif-s3box3` |

The BOX-3 has the Voice PE's own chip, so Igor's firmware is the shortest path of all; the one question is cancelling its own echo
without the Voice PE's extra chip. The Home Assistant Voice PE itself (`devices/nabucasa-voice-pe`) is prepared and is the reference.

## Not now

Popular devices that cannot be done today, and why. A device here is recognized by `whatis.py` and the person is told honestly.

| Device | Names | Why not |
|---|---|---|
| Echo Show 10 | `theia` | Its chip (MT8183) is one Igor knows, but no public unlock exists for this model |
| Echo Show 5, 3rd gen | `hypnos` | Newer board (a different platform), no public unlock |
| Echo Show 8, 3rd gen | `rhodes` | Newer board, no public unlock |
| Fire HD 10 (2019) | `maverick`, `KFMAWI` | MT8183 like the 2021, but the unlock is tethered and only early units have the way in; prepare it once a unit is in hand |
| Fire HD 8 (2020) | `onyx` | MT8168, a new chip for Igor, and its preloader was patched; the way in is fragile |
| Fire 7 (2022) | `quartz` | MT8168, as onyx |
| Fire HD 8 (2022) | `raspite` | MT8169, the newest chip, unlock unproven on current firmware |
| Fire Max 11 | `sunstone` | The best hardware, and a real unlock, but an all-new chip (MT8188): kernel, screen and sound from scratch |
| Google Nest Hub, 2nd gen | `elaine` | Can run Linux, but only on firmware from before December 2021, and it needs a Raspberry Pi Pico and the case opened |
| Google Nest Hub, 1st gen | `estelle` | Its boot ROM is locked behind a password nobody has; no way in shown on a retail unit |
| Meta Portal | `omni`, `cipher` | The bootloader is locked and only Meta can sign an unlock; at best an Android app, which Igor is not |
| Samsung Galaxy Tab A9 / A11 | `A9`, `A11` | Today's cheap tablets, but no usable Linux base was found for them |

Older Echos on an Intel chip (the Show 1st and 2nd gen), the Echo Dot with a clock, the Nest Hub Max, and the current onn and
best-selling Samsung tablets are out too, for the same kinds of reason: a locked way in, or no Linux to build on.

## How a report comes back into this file

When somebody shares how it went (`skills/add-a-device/references/sharing.md`), their issue is read for what the notes did not have: a
Fire OS version that worked or did not, a sound path found, a trap. The device's `notes.md` gains a line under **Where it stands** with
the date, and when a device is first shown to start, its `status` moves from `described` to `experimental` and it moves up to "Runs on it
now" here. A device from "Not now" that someone finds a way onto gets a folder and moves up to "Prepared". That is how the list stays
honest and current.
