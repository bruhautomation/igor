# MediaTek MT8516 in Amazon's Echo Dot 3

**Nobody has run OpenIgor on this chip.** These are the TECHO5 project's findings (MIT License,
github.com/HuskerMinion/techo5). Check each before relying on it.

- **There is no way in below the bootloader. A bad write to the start-up parts is permanent.**
- The 2019 board has raw flash, written through UBI. Tools for ordinary storage do not work on it.
- There are two halves, A and B. Fire OS can stay in A. The bootloader never goes back by itself.
- The start-up image may not be larger than 4 MB.
- **A playback buffer of 36 KB or less crashes the kernel.**
- The speaker takes 96 kHz only. 48 kHz gives static and 32-bit samples give silence.
- Never unload the Wi-Fi driver: the kernel crashes.
- wpa_supplicant 2.11 fails to join. 2.10 works.
- There is about 12 MB to spare for updates, so an update has to replace what is there.
