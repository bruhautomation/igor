# Amazon Echo Show 8, 2nd generation (2021)

The Echo with an 8 inch screen. Igor replaces Amazon's software, all of it. The first generation, from 2019, is another device.

**Put Igor on it:** plug it into your computer, open [Claude Code](https://claude.com/claude-code) and paste:

> Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.

Or do it yourself: [take the lock off, once](install.md), then `python install.py`.

| Part | Works | Notes |
|---|---|---|
| Screen | Yes | On its long side, with every listening display |
| Four microphones | Yes | They heard the Echo's own speaker in a test |
| Speaker | Yes | With this unit's own tuning, which protects it |
| Light sensor | Yes | The lux are not calibrated |
| Wi-Fi | Yes | |
| Live cameras | Yes | As video, decoded on the Echo, up to 1920x1080. The decoder was tested on a computer that acts like its processor, not timed on the Echo |
| Touch | Not checked | Nobody has touched it in a test yet |
| Volume buttons, microphone button | Not checked | |
| Camera | Not checked | Still pictures, 1056x784. Off until you turn it on. The microphone button cuts it too |
| Bluetooth | No | |

One is in use, since December 2026.

## What to know

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- No soldering and no opening.
- **Never write tee1, lk or the preloader.** The device cannot be brought back.
- If Igor does not run on it, the Echo goes back to what it had before, by itself. The same holds for every update. It has one start-up
  partition only: should its kernel not even begin, the way back is the recovery system, over the cable.

## Its kernel

Linux 6.18 with a dozen changes, in [kernel/](kernel). `kernel/build <work folder> ~/openigor-parts/amazon-athena` makes it, and the
releases are built that way. The Wi-Fi's software is MediaTek's own, from the linux-firmware collection.

What the chip needs is in its [notes](../../chips/mt8183/notes.md).
