# Notes: Echo Dot, 3rd generation, 2018 board

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Next: the checks below, then the unlock.

Every fact here is *reported*, unless it says otherwise. Amazon's name for it is `donut`. What the chip needs is in [its notes](../../chips/mt8516/notes.md).

## Look first, change nothing

1. The label on the bottom: **D9N29T**. `C78MP8` is the 2019 board, `amazon-crumpet`: other storage, another unlock. The Dot with a clock on its front is a third
   board, and no way in is published for it.
2. Keep it off the Wi-Fi. Amazon may update it to a version that cannot be unlocked.
3. A Dot with Amazon's software says nothing over USB, and has no socket for it. There is no more to look at before the base comes off.

## Getting in

USB is on pads under the base. **Unplug the Dot, and connect three wires only,** by soldering or with spring pins in a printed holder:

| Wire | Pad |
|---|---|
| D− (usually white) | TM4 |
| D+ (usually green) | TM5 |
| ground (black) | TM1 or TM3 |
| **five volts (red)** | **never. The Dot runs from its own power supply** |

Colors can be wrong: check the cable with a meter, and check for shorts before there is power. The pins must not move while something is written.

[firebreak](https://github.com/bboe/firebreak) runs [the unlock by R0rt1z2](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-echo-dot-3rd-gen-2018-donut.4801400/) (kamakiri for `donut`):

```
uvx firebreak@latest unlock
```

- It says when to press a button. By hand, with the thread's own files: begin with the Dot off, then hold the **action** button while the power goes in.
- It was run on real ones from a Mac. **The first half failed for its author on Linux in November 2026**, so read its page for the state of that. Windows: as administrator, and with
  `--managed-python`.
- After the last step the Dot sometimes shows nothing on USB. It then asks for the power to be pulled and put back, and goes on.
- It erases everything. `firebreak backup <folder>` copies every partition afterwards. That folder is private.

**The way back:** `firebreak stock` puts Fire OS 6 on it again and locks it. Others did that on a real one.

## What to expect of the hardware

- **Speaker:** a TAS2770. 96 kHz and 16 bits: 48 kHz gives static, 32 bits give silence. The headphone jack is another path that takes 48 kHz only.
- **A playback buffer of 36 KB or less crashes the kernel.**
- **Microphones:** `pcmC0D1c`, 16 kHz, four of them. What the speaker plays can be recorded on device 7.
- **Wi-Fi:** an MT7668. Never unload its driver: the kernel crashes. wpa_supplicant 2.11 fails to join as it is; 2.10 works on the 2019 board.
- **A start-up system of our own** has to be loaded at `0x43478000`. At the usual address it lies over the place where crashes are recorded.
- The recovery system is in the partition `swdl`. There are two halves, A and B.
- The lights are an IS31FL3236, as in the Echo Dot 2, twelve of them.

## Nobody knows yet

- How much memory and storage it has.
- Whether `amazon-crumpet`'s settings for the microphones and the amplifier are right here too. They were gathered on this board, by others.
- The file that takes the lights' colors, and which light is in front.
- How Igor starts on it: which partition, how large, and how it gets back to the other half when it fails.

## Sources

- [firebreak](https://github.com/bboe/firebreak) and its [notes on this model](https://github.com/bboe/firebreak/blob/main/docs/unlocking.md#echo-dot-3rd-generation), read 2026-12-31.
- [Kiosk Satellite's image for it](https://github.com/jxlarrea/lineageos-echo-kiosk-satellite/blob/main/docs/echo-dot-3rd-gen.md): Android that runs on it.
- The pads, the chips on the board and the traps: others' findings, see [NOTICE](../../NOTICE).
- The number it calls itself by: a [public list](https://github.com/alandtse/alexa_media_player/blob/dev/custom_components/alexa_media/const.py) that is right about the four Echos here. It has two for a Dot of the 3rd generation besides the 2019 one.
