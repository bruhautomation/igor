# Amazon Echo, 2nd generation (2017)

The cylinder with a ring of twelve lights and a cover that comes off. Igor replaces Amazon's software.

| Part | Works | Notes |
|---|---|---|
| Seven microphones | Not tested | They are found and start. The one unit here had them off, and they stayed off |
| Speaker | Yes | With the maker's own sound filter, read from the unit. Heard by a microphone in the same room |
| Light ring | Yes | Every color and movement can be chosen |
| Volume and action buttons | Yes | Each can be given other jobs. The action button is not tested |
| Microphone button | Yes | Microphones that were off stay off when Igor moves in |
| Wi-Fi | Yes | WPA2. WPA3 does not work |
| Light sensor | Yes | Night mode can go by it |
| Bluetooth | No | |

Nobody has pressed the real buttons in a test yet, nor run it for days: the volume buttons were tested by sending their signals.

## What to know before starting

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- An Echo with Amazon's software has to be opened, and three pads inside connected by soldering or with probes.
  **Never connect five volts.**
- **Never go back to Fire OS 5 or an older unlock afterwards.** It destroys the device for good.

## Installing

Igor goes on top of the small Linux that [TECHO5](https://github.com/HuskerMinion/techo5) made for this Echo
(MIT License): it starts the hardware, and keeps two systems so that a bad update goes back by itself.

1. Unlock the Echo and put TECHO5 on it, as that project describes. Keep the backup it makes.
2. Save the root file system of the same release as `~/openigor-parts/amazon-radar/rootfs.tar.gz`. Version 1.0.119 is
   known to work.
3. Build: `tools/build amazon-radar out`, on Linux or in WSL.
4. Move it over your Wi-Fi, as [Moving from TECHO5](../../docs/MOVING-FROM-TECHO5.md) says. Installing over USB is not tested.

Its name, its Wi-Fi and its place in Home Assistant stay. If Igor does not stay up, the Echo goes back to TECHO5
by itself.

What the chip needs is in its [notes](../../chips/mt8163).
