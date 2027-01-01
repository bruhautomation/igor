# Notes: Echo Dot, 4th generation (2020)

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Its chip, the MT8512, is new to Igor but a near relative of the Echo Dot 3's,
so the Dot 3 (`amazon-donut`) is the guide. Next: the checks below, then the unlock.

Every fact here is *reported*. Amazon's name for it is `brownie`. What the chip needs is in [its notes](../../chips/mt8512/notes.md).

## Look first, change nothing

1. The label on the bottom: **B7W64E**. The ball-shaped Dot with a clock on its front is the same board (`ganache`); the Echo of 2020 (`L4S3RE`) shares the chip on another board.
2. Keep it off the Wi-Fi. Amazon may update it to a version that cannot be unlocked.
3. A Dot with Amazon's software says nothing over USB, and has no socket for it. There is no more to look at before the base comes off.

## Getting in

USB is on a six-pad header under the rubber foot. **Unplug the Dot, and connect three wires only,** by soldering or with spring pins in a printed holder:

| Wire | Pad |
|---|---|
| D+ (usually green) | TM48 |
| D− (usually white) | TM49 |
| ground (black) | TM80 or TM92 |
| **twelve volts** | **TM91 — never. Cover it first (a drop of nail polish), or the board can be destroyed** |
| five volts (red) | never. The Dot runs from its own power supply |

Colors can be wrong: check the cable with a meter, and check for shorts before there is power. Shorten the untwisted part of D+ and D− or the signal is garbled. The pins must not move while something is written.

[firebreak](https://github.com/bboe/firebreak) reaches this board through its `laser` route, from Amazon's own software, with no rooting first. Read its page for the exact command and the state of the Dot 4 on it; run it with the thread's own files.

- It erases everything and unlocks the bootloader, then a recovery system can be started.
- **Never write `preloader`, `lk` or `tee1`** with anything but the unlock's files.
- Copy every partition before Igor is built.

**The way back:** firebreak puts Fire OS on it again and locks it. Others did that on a real one.

## What to expect of the hardware

- **Speaker:** a TI TAS5805M **or** a Maxim MAX98396, which differs from unit to unit and is driven differently. **A MAX98396 starts about 30 dB down** in a safe mode that has to be cleared, or it is very quiet. There is a 3.5 mm jack as well.
- **Microphones:** four, a TI TLV320ADC5140 or an AKM AK5704 by unit, at 96 kHz. **Opening them while Fire OS still holds the sound engine crashes the kernel** (see the chip notes).
- **Lights:** twelve, a TI LP5036. The model with a clock adds a four-digit display on the same kind of chip.
- **Wi-Fi and Bluetooth:** an MT7663 over SDIO, with the patched wpa_supplicant. Never unload its driver.
- A light sensor, a TSL2572, good for dimming.

## Nobody knows yet

- How much memory and storage it has, and how large an Igor start-up image may be.
- Which amplifier a given unit has, until it is read, and the right settings for each. Others gathered those on this board.
- How Igor starts on it: which partition, how large, and how it gets back to the other half when it fails.
- The file that takes the lights' colors, and which light is in front.

## Sources

- [firebreak](https://github.com/bboe/firebreak), read 2026-12-31: the unlock family this board belongs to.
- [Kiosk Satellite's Echo images](https://github.com/jxlarrea/lineageos-echo-kiosk-satellite) and [R0rt1z2](https://github.com/R0rt1z2)'s Echo unlock and LineageOS work, which the Echo ports build on.
- The pads, the chips on the board, the amplifier trap and the 12 volt pad: others' findings, see [NOTICE](../../NOTICE).
- The number it calls itself by: a [public list](https://github.com/alandtse/alexa_media_player/blob/dev/custom_components/alexa_media/const.py).
