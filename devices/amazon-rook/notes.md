# Notes: Echo Spot, 1st generation

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Next: the checks below, then the unlock.

Every fact here is *reported*, unless it says otherwise. Amazon's name for it is `rook`.

## Look first, change nothing

1. The label: **VN94DQ**. A round screen that fills the front. The Echo Spot of 2024 has half a screen and Amazon's new system, and cannot be done.
2. **Is the picture steady?** Many of these screens flicker, shake or go dark with age. That is the hardware.
3. Keep it off the Wi-Fi. Amazon may update it to a version that cannot be unlocked.
4. `uvx firebreak@latest fastboot` starts the mode in which it only answers questions, and writes nothing. Then
   `python skills/add-a-device/scripts/whatis.py`. It should call itself `AEORK`.

## Getting in

[firebreak](https://github.com/bboe/firebreak) runs [the unlock by R0rt1z2](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-echo-spot-2017-rook.4754878/) for this model, on Fire OS 5.5.6.9 (9181):

```
uvx firebreak@latest unlock
```

- It erases everything. `firebreak backup <folder>` copies every partition afterwards. That folder is private.
- **It has no second way in.** Never write its preloader, `lk` or `tee1`: a mistake there is final.
- Fire OS checks its system partition at each start: a change there stops it from starting. And it writes its own recovery system back over TWRP.

**The way back:** `firebreak stock` puts Fire OS 5 on it again.

## What to expect of the hardware

- **Microphones:** `pcmC0D22c`, 16 kHz. Channels 0 to 3 are microphones, 4 and 5 what the speaker plays, and here that copy is good for cancelling the echo.
- **Speaker:** a TLV320AIC32x4, as in the Echo 2, and an amplifier. The jack switches it off.
- **Playback:** with nothing else open, a buffer of more than 12 KB on `pcmC0D0p` crashes others' 4.9 kernel.
- **Wi-Fi and Bluetooth** are a Broadcom BCM43569, Wi-Fi over USB inside the device. No other Echo here has that. Every unit starts with the same address: its own is in
  `/proc/idme/mac_addr` and has to be set while the link is down.

## Nobody knows yet

- How much memory and storage it has, and what the kernel calls the touch panel.
- Which kernel Igor would start: the unit's own 3.18 or older, or the 4.9 that LineageOS has.
- How Igor should look on a round screen. That is a change to shared code, for every round screen.

## Sources

- [firebreak](https://github.com/bboe/firebreak) and its [notes on this model](https://github.com/bboe/firebreak/blob/main/docs/unlocking.md#echo-spot-1st-generation), read 2026-12-31.
- The chips on the board and the traps: others' findings, see [NOTICE](../../NOTICE).
- The number it calls itself by: a [public list](https://github.com/alandtse/alexa_media_player/blob/dev/custom_components/alexa_media/const.py) that is right about the four Echos here.
