# MediaTek MT8167

**Nobody has run Igor on this chip.** All of this is *reported*, from Lenovo's first Smart Clock (kernel 4.4.95).

- It is a near relative of the MT8516 in the Echo Dot 3, with a screen. The sound part of the kernel carries that chip's name.
- **A way in below everything exists:** [mtkclient](https://github.com/bkerler/mtkclient) gets into its boot ROM. A full copy made there is the safety net, so make it first.
- The bootloader starts the chip's watchdog. A start-up system that does not feed it is restarted.
- The numbers of the pins in Linux are 387 plus the chip's own.
- Xiaomi's Mi Smart Clock (X04G) has this chip too, and people have started a current Linux on it. Its files do not fit another device.
