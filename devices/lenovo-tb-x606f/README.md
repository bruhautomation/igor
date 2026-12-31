# Lenovo Tab M10 FHD Plus, 2nd generation (TB-X606F)

The 10.3-inch Android tablet of 2020, with Wi-Fi only.

**Nobody has started Igor on this tablet yet.** What Igor needs for it is built, and installing, updating and going back were
rehearsed on an emulated tablet. The hardware was not: what drives it is taken from Lenovo's kernel source and Android 10, and from
others who ran a Linux of their own on it. So there is no ready file to download. The first try needs somebody who is willing to put
Android back.

**Check the model.** It says TB-X606F on the back. The TB-X606X has a phone radio, and the TB-X606FA came with the smart dock. They look
the same and have other firmware.

| Part | Igor has | Seen working on the tablet |
|---|---|---|
| Start, from the recovery partition | Yes | Another Linux starts this way |
| Screen, 1200 x 1920 | Yes | No |
| Touch | Yes, for the panels of three makers | No |
| Dimming | Yes | No |
| Speakers | Yes, both together | No |
| Microphone | Yes, one of two | No |
| Power and volume buttons | Yes | No |
| Wi-Fi, 2.4 and 5 GHz | Yes, with Lenovo's own drivers from the tablet | No |
| Bluetooth | Yes, the same way | No |
| Battery level | Yes | No |
| Holding the charge at 80% | No | |
| Light and motion sensors | No: a processor of their own reads them, and it sleeps when the tablet starts this way | |
| Cameras | No | |

## What to know before starting

- **Everything on the tablet is erased:** unlocking does that by itself.
- Android 10 must be on it. Do not put Android 9 on a tablet that had 10.
- Igor goes in the recovery, cache and data partitions. Android's own stay as they are, and Igor uses the kernel and the radio's drivers in
  them. With `para` emptied and the data erased, Android starts again.
- Lenovo's own rescue tool (*Software Fix*) writes all of Android again.
- **Never write the preloader, `lk` or `tee1`, and never choose "format all"** in a flashing tool: that erases the calibration of the
  Wi-Fi, which nothing else can replace.

How to do it is in [first-try.md](first-try.md). What the chip needs is in its [notes](../../chips/mt6765/notes.md).
