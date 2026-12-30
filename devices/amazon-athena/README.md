# Amazon Echo Show 8, 2nd generation (2021)

The Echo with an 8 inch screen. OpenIgor replaces Amazon's software. The first generation, from 2019, is another device.

| Part | Works | Notes |
|---|---|---|
| Screen | Yes | On its long side, with every listening display |
| Four microphones | Yes | They heard the Echo's own speaker in a test. The wake word by voice was not tried yet |
| Speaker | Yes | |
| Light sensor | Yes | The lux are not calibrated |
| Wi-Fi | Yes | |
| Touch | Not checked | Nobody has touched it in a test yet |
| Volume buttons, microphone button | Not checked | |
| Camera | Not checked | Still pictures, 1056x784. Off until you turn it on. The microphone button cuts it too |
| Bluetooth | No | |

One unit runs it, since December 2026. Nobody has run it for days.

## What to know before starting

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- No soldering and no opening.
- **Never write tee1, lk or the preloader.** The device cannot be brought back.

## Installing

OpenIgor goes on top of the small Linux that [TECHO5](https://github.com/HuskerMinion/techo5) made for this Echo
(MIT License): it starts the hardware, protects the speaker with the unit's own tuning, and keeps two systems so that a bad
update goes back by itself.

1. Unlock the Echo and put TECHO5 on it, with its own 6.18 kernel, as its page for this Echo describes. Keep the backup it
   makes.
2. Save the root file system of a TECHO5 release for this Echo as `~/openigor-parts/amazon-athena/rootfs.tar.gz`. Version
   1.6.88 is known to work.
3. Build: `tools/build amazon-athena out`, on Linux or in WSL.
4. Follow [Moving from TECHO5](../../docs/MOVING-FROM-TECHO5.md). It goes over Wi-Fi and needs no cable.

It takes about ten minutes, and OpenIgor has to run for five of them before the Echo keeps it. If it does not start, the
Echo tries three times, 15 minutes each, and then goes back to TECHO5 by itself.

What the chip needs is in its [notes](../../chips/mt8183).
