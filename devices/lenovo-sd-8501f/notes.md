# Notes: Lenovo Smart Display 8

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Android 11 (LineageOS 18.1) runs on several owners' displays, with sound, microphones,
sensors and radio. No board file for a current Linux is published in a place this project could check: that is the work.

Every fact here is *reported*. Lenovo's name for it is `amber`.

## Look first, change nothing

1. The label: **SD-8501F**. The 10 inch one is SD-X701B (`blueberry`) and largely the same. Japan's SD-X501F has no amplifier for the speaker. The 7 inch CD-17302F is another device: nothing here fits it.
2. The USB-C port is behind the rubber cover at the bottom right of the back. The plug points straight down: let that end hang over the edge of a table.
3. **Two modes, both with a black screen.** Take the power off, hold the buttons, give it power, let go after 3 to 5 seconds. After about 15 seconds they reset it. Lenovo's logo means that it started as usual: again.
   - **both volume buttons:** emergency mode, `05c6:9008`
   - **volume down:** fastboot, `18d1:d00d`
4. In fastboot, these only read:

   ```
   fastboot getvar at-vboot-state
   fastboot getvar current-slot
   fastboot getvar version-bootloader
   ```

   An 8 inch one shows `at-perm-attr-hash=802e273eca8ccaaa69b1623f96cd7e11`; some show no such line. An empty `version-bootloader` means Lenovo's first software of 2018, which is unlocked in another way.
5. Copy the storage in emergency mode before anything else: 55 partitions besides `userdata`, about 2.5 GB.

## Getting in

Its verified start is unlocked in fastboot with a key that got out, collected in [this thread](https://xdaforums.com/t/lenovo-smart-display-8-10-amber-blueberry-avb-bootloader-unlock-firmware.4472049/). `fastboot flashing unlock` is refused, and that is as it should be.
Done is when `at-vboot-state` says `avb-locked=0`. `bootloader-locked` stays `1`.

- With the software of 2018 the usual way answers "unknown command". `fastboot oem at-unlock-vboot default_credential` is the older one.
- **Never run `fastboot oem at-lock-vboot` while another system is on it.** It can be lost for good.
- **Two halves, A and B.** Look which one runs. If the start-up parts of the two halves differ, use the half that runs: the other one can be too old.
- **Do not "repair" the partition table.** Others report that its bootloader relies on a copy in the middle of the storage that tools take for a fault.
- Never take a start-up part from another display.

**A way back:** the copy, written in emergency mode, and only then the lock. It is private: it holds the keys and addresses of the one unit, and fits no other.

## What to expect of the hardware

- **Screen:** 800 by 1280. **Touch:** Himax HX83100A.
- **Speaker:** an amplifier by Texas Instruments. Sources name two different ones, TAS5805M and TAS5825M: look at the bus. **Microphones:** said to be four, of which two are heard at a time.
- **Sensors:** light and proximity in one VCNL4200, movement in a BMA253. **The warning about the VCNL4200 in the [ThinkSmart View's notes](../lenovo-cd-18781y/notes.md#what-to-expect-of-the-hardware) holds here too.**
- **Camera:** an OV5693 behind a slide.

## Nobody knows yet

- How much memory it has. How large the whole storage is.
- The amplifier, for certain, and where its settings are on the unit.
- Which panel it has, and whether later ones have another.
- Whether lk2nd starts here, or Lenovo's bootloader can start a kernel of ours directly.

## Sources

- [Android for it, step by step with a check for each](https://github.com/TRusselo/lenovo-display-ha-kiosk/blob/main/devices/amber/README.md), read 2026-12-31, and [the project that followed](https://github.com/TRusselo/lineageos-lenovo-smart-display-kiosk-satellite). Both were largely written by an AI and tested by owners, as they say themselves.
- [The unlock's thread](https://xdaforums.com/t/lenovo-smart-display-8-10-amber-blueberry-avb-bootloader-unlock-firmware.4472049/). It keeps programs out: read it yourself first.
- The chips on the board: others' findings, see [NOTICE](../../NOTICE).
