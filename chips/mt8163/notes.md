# MediaTek MT8163 in Amazon's Echos

OpenIgor runs on this chip in the Echo Dot of 2016. Most of these are the TECHO5 project's findings (MIT License,
github.com/HuskerMinion/techo5).

- Amazon's bootloader adds `skip_initramfs` when it starts from a boot partition. TECHO5 puts its start-up
  image in the recovery partition instead.
- The kernel is Amazon's 3.18, rebuilt. It has no devtmpfs, so `base/init` cannot start as it is: it needs
  `mdev` and a tmpfs on `/dev`. It has no overlayfs, squashfs or namespaces either.
- USB is Android's own gadget, not configfs. Windows gives its serial port the Android driver, so no COM port
  appears: `tools/usbconsole.py` speaks to it as it is.
- An ordinary user cannot open port 80, and gets no network at all unless it is in group 3003 (`inet`).
- Wi-Fi needs a helper program after every start, and firmware from the unit's own Fire OS. WPA3 does not
  work.
- The clock starts in 2010, so nothing that checks certificates works before the time is set.
- Microphone and speaker are closed after a bare start: silence is no sign of a broken driver.
- **Never read `amz_privacy/power_button_state`.** It restarts the device. A tool that walks all of `/sys`
  does it by accident.
