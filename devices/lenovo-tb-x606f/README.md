# Lenovo Tab M10 FHD Plus, 2nd generation (TB-X606F)

The 10.3-inch Android tablet of 2020, with Wi-Fi only.

**Igor runs on one of these since 31 December 2026.** It was installed, updated twice, and came up by itself each time. That is one
tablet and one day, so there is no ready file to download yet: [first-try.md](first-try.md) says how to build it and put it on.

**Check the model.** It says TB-X606F on the back. The TB-X606X has a phone radio, and the TB-X606FA came with the smart dock. They look
the same and have other firmware.

| Part | Igor has | Seen working on the tablet |
|---|---|---|
| Start and updates, with going back | Yes | Yes. Going back was only rehearsed |
| Screen, 1200 x 1920 | Yes | Yes, and the picture turns with the tablet |
| Touch | Yes, for the panels of three makers | Yes, on this tablet's panel |
| Dimming | Yes | Not yet |
| Speakers | Yes, both together | Measured, not yet judged by ear: the tablet's own microphone hears a quiet tone 64 dB louder than before the headphone output that feeds them was switched on |
| Microphone | Yes, one of two | Yes, "Hey Igor" is heard |
| Power and volume buttons | Yes | Volume yes, power not yet |
| Wi-Fi, 2.4 and 5 GHz | Yes, with Lenovo's own drivers from the tablet | Yes, on 5 GHz |
| Bluetooth | Yes, the same way | It starts. Not yet tried with another device |
| Battery level | Yes, estimated from the volts | Yes |
| Holding the charge at 80% | No | |
| Light and proximity sensors | Yes | They give values. Not yet compared with anything |
| Motion sensor | Yes | Yes |
| Cover magnet, and the sensor for a hand on the edge | No | The kernel has both |
| Cameras, front and back | Yes, one at a time, 648 x 486 and 816 x 612 | One real picture of each: the colors are right, and they are upright while the tablet lies on its long side. The picture does not turn with the tablet. The back one was not sharp up close, probably because Igor does not move its lens yet |

## What to know before starting

- **Everything on the tablet is erased:** unlocking does that by itself.
- Android 10 must be on it. Do not put Android 9 on a tablet that had 10.
- Igor goes in the boot, recovery, cache and data partitions. Android's others stay as they are, and Igor uses the kernel and the radio's
  drivers in them. What started Android is kept in `/data/igor-os/android.gz` and in the installer's backup: with that back in `boot`
  and the data erased, Android starts again. Nobody has tried that yet.
- Lenovo's own rescue tool (*Software Fix*) writes all of Android again.
- **Never write the preloader, `lk` or `tee1`, and never choose "format all"** in a flashing tool: that erases the calibration of the
  Wi-Fi, which nothing else can replace.

How to do it is in [first-try.md](first-try.md). What the chip needs is in its [notes](../../chips/mt6765/notes.md).
