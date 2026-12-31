# MediaTek MT6765 (Helio P22, P22T, MT8768)

**Nobody has run Igor on this chip.** Installing and going back were rehearsed in the emulator. The rest comes from makers' kernel
sources and from others' work, and is to be checked.

- One of each partition, no halves. The start-up image has version 2, with the device tree inside. An older kernel image without one does
  not start.
- **Igor's start-up system is in `recovery`**, with the kernel and device tree of the unit's own `boot`. `para`, which others call `misc`,
  tells the bootloader to start from there. After an ordinary start the bootloader protects the start of the storage: writing seems to
  work, and nothing is written. Started from recovery it is not protected.
- Started this way, the bootloader does not wake the processor that reads the sensors: no light, motion or proximity.
- The maker's 4.9 kernel cannot unpack xz, so the start-up system is gzip. It has no devtmpfs, squashfs or namespaces, and its own
  Bluetooth is not built in.
- The screen is a framebuffer, `/dev/fb0`. Its light is in `/sys/class/leds/lcd-backlight`, not in `backlight`.
- Wi-Fi and Bluetooth are modules on the `vendor` partition. The order counts: `wmt_drv`, then the chip has to be told what it is, then
  `wmt_chrdev_wifi`, `wlan_drv_gen4m` and `bt_drv`. `igorstart radio` does that, and answers the driver when it asks for its patches.
- The calibration is a file on `nvdata`, `APCFG/APRDEB/WIFI`, given to the driver before it is switched on. Without it the
  radio has no address of its own.
- `/proc/last_kmsg` and the `expdb` partition hold what was said before a crash.
- Charging can be stopped through `/proc/mtk_battery_cmd/current_cmd`. Igor does not use it yet.

Read: [the kernel source](https://github.com/redzrush101/tb-x606f-kernel), [a port of Ubuntu
Touch](https://github.com/stevenrezzonico/ubuntu-touch-lenovo-tb-x606f) and [TWRP's
files](https://github.com/Yahoo-Mike/recovery_device_lenovo_X606FA) for Lenovo's tablet with this chip.
