# Notes: Fire HD 8 (2017)

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Its chip is the one in the Echo Dot 2 and the Echo 2, on which Igor runs,
so the radios and the way sound is driven should carry over. The Fire's kernel is a 4.9, newer than the Echoes' 3.18, so the drivers differ. Next: the checks below, then the unlock.

Every fact here is *reported*. Amazon's name for it is `douglas`, and the label says `KFDOWI`.

## Look first, change nothing

1. The label: **KFDOWI**. Of the MT8163 Fire tablets it has the best-documented Linux: a postmarketOS port to borrow screen and touch from.
2. **Keep it off the Wi-Fi** until you have decided. An update can raise the Fire OS version past what the unlock covers, and Amazon does not let it go back on its own.
3. Read the Fire OS version in Settings, under Device Options, System Updates.
4. `python skills/add-a-device/scripts/whatis.py` once USB debugging is allowed, or read the model from the label.

## Getting in

[amonet](https://github.com/chaosmaster/amonet), branch `mt8163-douglas`, by chaosmaster, through [its XDA thread](https://xdaforums.com/f/fire-hd-8-and-hd-10-original-android-development.4714/). Amazon never patched it, so every version is said to be covered.
**Unlike the Echoes, the tablet is not opened**: the chip's emergency mode is reached over the normal USB port.

- It erases everything and unlocks the bootloader. Then a recovery system (TWRP) can be started.
- **Never write `preloader`, `tee1` or `lk`** with anything but the unlock's own files. There is a recovery script for a half-written unit in the thread; a bootROM-level slip can still be permanent.
- Copy every partition from the recovery system before Igor is built.

**A way back:** the unlock's thread has Amazon's software and the steps to put it back.

## What to expect of the hardware

- 8 inch, 1280 by 800. Ten-finger touch. A light sensor, good for a wall. [postmarketOS has a page](https://wiki.postmarketos.org/wiki/Amazon_Fire_HD_8_2017_(amazon-douglas)) reporting that it boots, with Weston, the screen, touch and USB networking working. It keeps programs out: open it in a browser.
- **Sound is the open question.** On MediaTek's own kernels the Echoes drive sound through ALSA; whether this Fire's 4.9 kernel gives ALSA or the closed `/dev/eac` is not known. Until it does, it is a panel, not a voice device.
- 1.5 GB of memory. Enough for a dashboard, tighter for a wake word beside it.
- Wi-Fi and Bluetooth are the chip's own, as on the Echoes (`chips/mt8163/notes.md`): a helper after each start, firmware from the unit, and WPA3 does not work.

## Nobody knows yet

- Whether sound is ALSA or `/dev/eac` on this kernel. The single biggest question.
- Which kernel Igor starts: the unit's own 4.9, or a LineageOS build for it.
- How the Fire's screen, touch and backlight are named, against the Echoes'.

## Sources

- [amonet](https://github.com/chaosmaster/amonet) (branch `mt8163-douglas`) and R0rt1z2's [wall of shame](https://github.com/R0rt1z2/bootloader-unlock-wall-of-shame/blob/main/brands/amazon/README.md), read 2026-12-31: which versions are covered, that no case is opened.
- [The Fire HD development forum](https://xdaforums.com/f/fire-hd-8-and-hd-10-original-android-development.4714/). It keeps programs out: read the thread yourself first.
- The chip and the sound traps: others' findings, see [NOTICE](../../NOTICE).
