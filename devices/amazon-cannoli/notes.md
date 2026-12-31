# Notes: Echo Dot, 5th generation (2022)

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Its chip, the MT8519, is new to Igor but the close sibling of the Echo Dot 4's MT8512,
which in turn descends from the Dot 3's. Next: the checks below, then the unlock.

Every fact here is *reported*. Amazon's name for it is `cannoli`. What the chip needs is in [its notes](../../chips/mt8519/notes.md).

## Look first, change nothing

1. The label on the bottom: **C2N6L4**. The Dot 5 with a clock (`cheesecake`) and the Echo Pop (`churro`) share the chip but have their own ways in.
2. Keep it off the Wi-Fi. Amazon may update it to a version that cannot be unlocked.
3. A Dot with Amazon's software says nothing over USB, and has no socket for it. There is no more to look at before the base comes off.

## Getting in

USB is on pads under the rubber foot. **Unplug the Dot, and connect three wires only,** by soldering or with spring pins in a printed holder:

| Wire | Pad |
|---|---|
| D+ | a pad under the foot — read which from the unlock's own guide |
| D− | likewise |
| ground | likewise |
| **five volts (usually red)** | **never. Tape it over. The Dot runs from its own power supply** |

Colors can be wrong: check the cable with a meter, and check for shorts before there is power. Shorten the untwisted part of D+ and D− or the signal is garbled. The pins must not move while something is written.

[gamer-firebreak](https://github.com/Gamer92000/gamer-firebreak), a fork of firebreak for this Dot, unlocks the MT8519 bootloader over these pads and writes a recovery system (TWRP) into slot B. Read its page for the exact command; run it with its own files.

- It leaves Fire OS in the other half, so it need not erase everything. Still, copy every partition before Igor is built.
- **Never write `preloader`, `lk` or `tee1`** with anything but the unlock's files.
- A driver built to match the unit's kernel is needed for the speaker, microphones and light ring (see the chip notes). Nothing of others' is in this repository.

**The way back:** the half that still holds Fire OS; others also write Fire OS on it again.

## What to expect of the hardware

- **Speaker, microphones and a light ring**, all reached through a driver that must match the unit's own kernel. Others found a small fix-up module is needed beside it. None of that is here.
- **Wi-Fi and Bluetooth:** an MT7663 over SDIO, with the patched wpa_supplicant. Never unload its driver.
- No screen. The clock model (`cheesecake`) adds a display; this one does not.

## Nobody knows yet

- How much memory and storage it has, and how large an Igor start-up image may be.
- How the speaker, microphones and lights are named and driven once a matching kernel is in hand.
- How tight the bootROM's window is on this chip, and whether a given unit's fuses allow a downgrade. Others warn the bootROM is time-sensitive; no measured figure is confirmed here.
- How Igor starts on it: which half, how large, and how it gets back when it fails.

## Sources

- [gamer-firebreak](https://github.com/Gamer92000/gamer-firebreak) and [firebreak](https://github.com/bboe/firebreak), read 2026-12-31: the unlock for this Dot.
- [Kiosk Satellite's Echo Dot 5 image](https://github.com/jxlarrea/lineageos-echo-kiosk-satellite): an Android that runs on it, and the way in it relies on.
- The pads, the chip and the driver traps: others' findings, see [NOTICE](../../NOTICE).
- The number it calls itself by: a [public list](https://github.com/alandtse/alexa_media_player/blob/dev/custom_components/alexa_media/const.py).
