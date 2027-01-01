# MediaTek MT8183 in Amazon's Echo Show 8 (2021)

- Igor has its own Linux 6.18 for it (`devices/amazon-athena/kernel`). On Amazon's 4.4 a recording buffer over 48 KB crashes the kernel.
- **Never write tee1, lk or the preloader.** The device cannot be brought back.
- There is one boot partition of 16 MB, for kernel and start-up system together. Igor keeps the one before beside its settings.
- The bootloader adds which of several screen panels is fitted to the kernel's command line, and the serial number and Wi-Fi address to
  the device tree under `idme`.
- The amplifier needs tuning data from the unit's own start-up image, which protects the speaker. `chip` takes it out before
  anything is written. Without it the speaker stays off.
- The settings partition has quotas (`CONFIG_QUOTA`, `CONFIG_QFMT_V2`): without them in the kernel it cannot be written to.
- The sound card and the backlight can appear some seconds after the start.
- Two of the chip's I2C buses time out on this kernel, so they are driven by hand.
- Its Wi-Fi driver gives every unit the same hardware address. Igor sets the one from `idme`.

## The Fire HD 10 on this chip

The Fire HD 10 of 2021 (`trona`) and 2019 (`maverick`) have this chip too. Igor's own Linux 6.18 for `athena` is the starting point for them, and the reason sound can work there where it is stuck on the MT8163 Fires. Same chip, different board: how much of the kernel fits unchanged is to be found out. The way in is the Fire tablets' own (amonet / a temporary root), not the Echo's, and it is in `devices/amazon-trona/`.
