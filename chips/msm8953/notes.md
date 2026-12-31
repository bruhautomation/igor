# Qualcomm MSM8953, APQ8053 and SDM450

Nobody has run Igor on this chip yet. All of this is *reported*.

- **A current Linux exists:** [msm8953-mainline](https://github.com/msm8953-mainline/linux), branch `7.1.3/main` on 2026-12-31. It has board files for
  the Lenovo ThinkSmart View (`apq8053-lenovo-cd-18781y`) and the Tab M10 FHD (`sdm450-lenovo-tbx605f`). A board file is no proof that a part works.
- It is the newer sister of the chip in the Vizio XR6M10 (`chips/msm8916/`), with the same second bootloader, lk2nd, and the same emergency mode.
- **Emergency mode** (`05c6:9008`) is in the chip and works when nothing else does. It needs a loader file signed for the maker: without the right one
  there is no way back. Use a USB 2 port. On USB 3 the transfer often stops with a "Sahara" error.
- **Copy everything in emergency mode before the first write.** `persist`, `modemst1`, `modemst2`, `fsg` and `devinfo` belong to the one unit.
- **Never write** `sbl1`, `aboot`, `tz`, `rpm`, `devcfg`, `keymaster` or the partition table. lk2nd goes into the start-up partition, not over `aboot`.
