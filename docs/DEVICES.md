# Devices

What Igor runs on, what is prepared for whoever has one, and what cannot be done now. `python skills/add-a-device/scripts/whatis.py`
reads this file, so a plugged-in device that cannot be done is recognized and the person is told kindly. The same table is on the
website: <https://www.bruhautomation.com/igor/devices/>.

A word on how this was chosen. The devices here are the ones people most often already own and ask to reuse for Home Assistant:
old Echos and Echo Shows, Fire tablets, the Google-and-Lenovo smart displays, cheap wall panels, and the small voice boxes. The pick
weighs how many are out there against whether Igor can realistically run on one: a device is only prepared when somebody has shown a
safe way onto it and its parts are understood. Demand was read from the Home Assistant community's own long-running threads (the
ThinkSmart View, the Fire tablets and the smart clocks each have threads in the hundreds of posts); the ways in were checked against the
people who found them. Everything in the device folders is marked *reported* or *unknown*: **nobody has yet run Igor on any device in the
"prepared" list.**

## Supported devices

Grouped by kind, then by generation. **Start here** is the first step for that device. **Status** is *Runs now* (started on real
hardware) or *Prepared* (facts gathered, not run yet). **Firmware / build** says what you put on it — a *ready image* from the
[releases](https://github.com/bruhautomation/igor/releases/latest), one you *build yourself* on Linux or WSL, or *none yet* — and, for
the Echos whose unlock needs it, the Fire OS the device must be on before you start.

### Echo speakers

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| Echo Dot, 2nd gen (2016) | RS03QR | [Install](../devices/amazon-biscuit/install.md) | Runs now | Ready image<br><sub>needs Fire OS 6, to build 8888</sub> |
| Echo, 2nd gen (2017) | XC56PY | [Install](../devices/amazon-radar/install.md) | Runs now | Ready image<br><sub>needs Fire OS 6, to build 8888</sub> |
| Echo Dot, 3rd gen (2018) | D9N29T | [Head start](../devices/amazon-donut) | Prepared | Not yet |
| Echo Dot, 3rd gen (2019) | C78MP8 | [Head start](../devices/amazon-crumpet) | Prepared | Not yet |
| Echo Dot, 4th gen (2020) | B7W64E | [Head start](../devices/amazon-brownie) | Prepared | Not yet |
| Echo Dot, 5th gen (2022) | C2N6L4 | [Head start](../devices/amazon-cannoli) | Prepared | Not yet |

The Echo Dots have no screen. The Dot 4 and Dot 5 are the most-owned of all, but their chips (mt8512, mt8519) are new to Igor, so they
cost a chip port the mt8516 Dots do not.

### Echo Show & Spot

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| Echo Show 8, 2nd gen (2021) | A8H3N2 | [Install](../devices/amazon-athena/install.md) | Runs now | Ready image |
| Echo Show 8, 1st gen (2019) | C7H6N3 | [Head start](../devices/amazon-crown) | Prepared | Not yet<br><sub>needs Fire OS 6, builds 6074–8151</sub> |
| Echo Show 5, 1st gen (2019) | H23K37 | [Head start](../devices/amazon-checkers) | Prepared | Not yet<br><sub>needs Fire OS 6, 2024 bootloader</sub> |
| Echo Show 5, 2nd gen (2021) | C76N8S | [Head start](../devices/amazon-cronos) | Prepared | Not yet<br><sub>needs Fire OS 6, builds 6208–8892</sub> |
| Echo Spot, 1st gen (2017) | VN94DQ | [Head start](../devices/amazon-rook) | Prepared | Not yet<br><sub>needs Fire OS 5.5.6.9</sub> |

The Show 5s and the Show 8 1st gen share the Echo Dot 2's chip (mt8163), so Igor's radios and sound carry over; the screen and touch are
the new work. **Most promising of the prepared Echos:** these three Shows, because they add a screen to a chip Igor already drives.

### Fire tablets

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| Fire HD 8 (2017) | KFDOWI | [Head start](../devices/amazon-douglas) | Prepared | Not yet<br><sub>needs Fire OS, any version</sub> |
| Fire HD 8 (2018) | KFKAWI | [Head start](../devices/amazon-karnak) | Prepared | Not yet<br><sub>needs Fire OS 6.3.1.2 or later</sub> |
| Fire 7 (2019) | KFMUWI | [Head start](../devices/amazon-mustang) | Prepared | Not yet<br><sub>needs Fire OS, any version</sub> |
| Fire HD 10 (2021) | KFTRWI | [Head start](../devices/amazon-trona) | Prepared | Not yet<br><sub>needs Fire OS up to 7.3.2.1</sub> |

The MT8163 Fires share the Echo Dot 2's chip but run a newer kernel, where **sound is the open question**: panel first, voice once sound
is solved. The Fire HD 8 2016 (`KFGIWI`) is a near-identical sibling of the 2017 and 2018, prepared only by extension. **Most promising:**
the Fire HD 10 2021 — it is the MT8183 of the Echo Show 8 (2021), so Igor's own kernel with working sound is the head start. Its unlock
bricks some units for good, though, so it is the riskiest to try.

### Lenovo displays & tablets

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| ThinkSmart View | CD-18781Y | [Head start](../devices/lenovo-cd-18781y) | Prepared | Not yet |
| Smart Display 8 | SD-8501F | [Head start](../devices/lenovo-sd-8501f) | Prepared | Not yet |
| Smart Clock, 1st gen | CD-24501F | [Head start](../devices/lenovo-cd-24501f) | Prepared | Not yet |
| Tab M10 FHD Plus, 2nd gen (2020) | TB-X606F | [Build guide](../devices/lenovo-tb-x606f) | Runs now | Build yourself |

**Most promising of all the prepared devices: the Lenovo ThinkSmart View.** It has by far the strongest Home Assistant following, a
current Linux already carries a board file for it, and there is no risky bootloader unlock. The Smart Display 8 is its close relative and
shares the work.

### Panels & remotes

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| Sonoff NSPanel Pro 86 | — | [Head start](../devices/sonoff-nspanel-pro) | Prepared | Not yet |
| Vizio XR6M10 remote (6") | XR6M10 | [Build guide](../devices/vizio-xr6m10) | Runs now | Build yourself |

The Vizio builds from each tablet's own calibration, so there is no ready image: you build it yourself, and save the Wi-Fi calibration
first.

### Voice hardware

| Device | Model | Start here | Status | Firmware / build |
|---|---|---|---|---|
| Home Assistant Voice Preview Edition | — | [Install](../devices/nabucasa-voice-pe/install.md) | Runs now | Ready image |
| ESP32-S3-BOX-3 | — | [Head start](../devices/espressif-s3box3) | Prepared | Not yet |

The BOX-3 has the Voice PE's own chip, so Igor's firmware is the shortest path of all; the one question is cancelling its own echo
without the Voice PE's extra chip. The Voice PE is the reference.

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
the date, and when a device is first shown to start, its `status` moves from `described` to `experimental` and it moves up to "Runs now"
here. A device from "Not now" that someone finds a way onto gets a folder and moves up to "Prepared". That is how the list stays honest
and current.
