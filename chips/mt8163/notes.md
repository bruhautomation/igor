# MediaTek MT8163 in Amazon's Echos

In the Echo Dot of 2016 and the Echo of 2017. Igor runs on both.

- Amazon's bootloader adds `skip_initramfs` when it starts from a boot partition, so Igor's start-up system is in the recovery
  partition. `misc` tells the bootloader to start from there.
- When a start-up system does not start: hold **volume down** while plugging in, on an unlocked Echo. The ring turns through all colors, and
  `fastboot -s <serial> flash recovery <image>` writes the one from `backups/`. Tried on a Dot as far as fastboot answering. That mode
  leaves `misc` empty, so the next start is Amazon's: hold **volume up** while plugging in once, and Igor puts the message back.
- The kernel plays a show of its own on the ring when the device tree says `play-boot-animation`. `bootset` takes that out. The solid
  blue before it is the bootloader's, and stays.
- The kernel is Amazon's own 3.18, taken from the unit. It has no devtmpfs, overlayfs, squashfs or namespaces: `base/init` makes the
  devices with `mdev`.
- USB is Android's own gadget, not configfs. Windows gives its serial port the Android driver, so no COM port
  appears: `tools/usbconsole.py` speaks to it as it is.
- An ordinary user cannot open port 80, and gets no network at all unless it is in group 3003 (`inet`).
- Wi-Fi needs a helper after every start (`igorstart radio`), and firmware from the unit's own Fire OS. WPA3 does not work.
- `wlan0` cannot open a network. Writing `A` to `/dev/wmtWifi` makes a second interface that can, `ap0`, and `wlan0` stays joined
  meanwhile. The write reports an error although it worked.
- Bluetooth is a file, `/dev/stpbt`, once `igorstart radio` has woken the radio: opening it turns Bluetooth on. One packet for
  each write, reading without waiting only, and no more than 1024 bytes at a time or the log fills. The radio wakes with an address all of
  them share; the unit's own is in `/proc/idme/bt_mac_addr`.
- The clock starts in 2010, so nothing that checks certificates works before the time is set.
- Microphone and speaker are closed after a bare start: silence is no sign of a broken driver.
- **Never read `amz_privacy/power_button_state`.** It restarts the device. A tool that walks all of `/sys`
  does it by accident.

## The Fire tablets on this chip

The Fire HD 8 of 2016 (`giza`), 2017 (`douglas`) and 2018 (`karnak`), and the Fire 7 of 2019 (`mustang`), have this chip too, and Igor has never run on one.

- They run a **4.9 kernel**, not Amazon's 3.18 for the Echoes, so the drivers above are a guide, not a fit. The radios and their traps should still hold.
- The way in is not Igor's: [amonet](https://github.com/chaosmaster/amonet) over USB, with the case left shut, and it is in each device's own folder.
- **Sound is the open question.** The Echoes drive it through ALSA; whether the Fire's 4.9 kernel gives ALSA or MediaTek's closed `/dev/eac` is not known. Until it does, a Fire tablet is a panel, not a voice device.
