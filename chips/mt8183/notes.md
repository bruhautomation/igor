# MediaTek MT8183 in Amazon's Echo Show 8 (2021)

**Nobody has run OpenIgor on this chip.** These are the TECHO5 project's findings (MIT License,
github.com/HuskerMinion/techo5). Check each before relying on it.

- TECHO5 has a 6.18 kernel for it. That is the one to use: on Amazon's 4.4 a recording buffer over 48 KB
  crashes the kernel.
- **Never write tee1, lk or the preloader.** The device cannot be brought back.
- The amplifier needs tuning data from the unit's own start-up image, which protects the speaker. Leave the
  speaker off without it.
- The sound card and the backlight appear about 11 seconds after the start.
- Two of the chip's I2C buses time out on this kernel. TECHO5 drives them by hand.
- Wi-Fi and Bluetooth disturb each other at about one start in three. TECHO5 starts Bluetooth 8 seconds later.
- Units share a hardware address until each gets its own.
