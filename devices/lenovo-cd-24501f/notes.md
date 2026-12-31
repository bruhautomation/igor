# Notes: Lenovo Smart Clock

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Somebody runs an Alpine Linux on one, with screen, touch, speaker, microphones, light sensor, Wi-Fi and
Bluetooth, and described each step. Next: the cable, then the copy.

Every fact here is *reported*, most of it from that one unit. A second version of the board exists and nobody describes it.

## Look first, change nothing

1. The label: **CD-24501F**. CD-24502F is the Smart Clock 2, CD-24503F the Essential.
2. **The cable:** the port is a USB-A socket, as on a computer. It takes a cable with a USB-A plug on both ends. Never join two computers with it.
3. **Fastboot:** power off, cable in, hold **volume up**, power on, and keep holding for **20 to 30 seconds**. The screen stays dark. These only read:

   ```
   fastboot getvar unlocked
   fastboot getvar at-vboot-state
   ```
4. **Copy the whole storage before anything else**, in the chip's emergency mode, with [mtkclient](https://github.com/bkerler/mtkclient): the user area, about 7.3 GB and 40 minutes, and both boot areas. Power **and** cable off for some
   seconds, then in again while the tool waits. Which button to hold is not written down.

## Getting in

Two locks, in fastboot:

1. `fastboot flashing unlock`. After that `unlocked` says `yes`. The line `bootloader-locked: 1` stays, and means nothing.
2. The verified start, with a key that got out. The [thread](https://xdaforums.com/t/lenovo-smart-clock-bootloader-avb-unlock-firmware-region-changer-kernel-source.4130295/) has it. It is done when `avb-locked` says `0`.

`fastboot oem append-cmdline` is refused. What the kernel is to be told goes into the start-up image.

**Two halves.** Leave Lenovo's system in A, and use B. `fastboot set_active a` goes back to it. There is no recovery partition.

## What to expect of the hardware

- **Memory:** 1 GB, of which about 680 MB can be used. Tight for a dashboard next to a wake word.
- **Screen:** 480 by 800, an ST7701S, mounted on its side. `/dev/fb0` needs a change to the kernel, which is in the project below.
- **Speaker and microphones are silent until they are set up over the bus**, after every start: Lenovo's app did that, not the kernel. The amplifier is a TAS5805M on bus 2, address `0x2c`, the microphones' converter a TLV320ADC3101 on bus 1,
  `0x1b`, which answers only after a pulse on pin 411. The values are Lenovo's: they are read from the unit's own `oem` partition and never put in this repository. The speaker is wired as a bridge; in the usual mode the amplifier
  shuts itself off.
- **Sound:** `hw:0,0` plays at 48 kHz, `hw:0,1` records two channels, 48 kHz, 32 bit. Each recording begins with a click.
- **Buttons and the slide** are pins, not keys: volume up 429, volume down 576, the slide 410, low when the microphones are off.
- **Wi-Fi and Bluetooth:** an MT7668, with the maker's modules and files from the unit's `vendor` partition.
- The chip has a watchdog, which restarts the clock when nobody feeds it.

## Nobody knows yet

- Whether Igor's dashboard is usable in this much memory.
- What the second version of the board changes.
- Whether the wake word hears well next to a speaker this close.

## Sources

- [Linux on it, by kortregt](https://github.com/kortregt/lenovo-smart-clock-linux), read 2026-12-31. Its [hardware page](https://github.com/kortregt/lenovo-smart-clock-linux/blob/main/docs/hardware.md) lists every chip, bus and pin.
- [The kernel's source](https://github.com/deadman96385/android_kernel_lenovo_mt8167s), 4.4.95.
- [Notes on the clock](https://github.com/untocodes/lenovo-cube-hacking), with the pins of its console.
- [The unlock's thread](https://xdaforums.com/t/lenovo-smart-clock-bootloader-avb-unlock-firmware-region-changer-kernel-source.4130295/). It keeps programs out: read it yourself first.
