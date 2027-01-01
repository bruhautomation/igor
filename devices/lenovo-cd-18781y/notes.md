# Notes: Lenovo ThinkSmart View

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Next: the checks below, then a full copy in emergency mode.
Of all prepared devices without a chip Igor knows, this one has the shortest way.

Every fact here is *reported*, or *listed* in its board file, unless it says otherwise.

## Look first, change nothing

1. The label: **CD-18781Y**. Lenovo's Smart Displays (SD-8501F, SD-X701B, CD-17302F) look alike, ran Google's system, and need other files.
2. The USB port is under the rubber foot, at the bottom when it stands on its long side. Pull the rubber out. Use a cable that carries data and a **USB 2 port**: on USB 3 the
   transfer often stops with a "Sahara" error.
3. **Emergency mode:** take the power off, hold **both volume buttons**, give it power, let go after 5 to 10 seconds. The screen stays black, and
   `python skills/add-a-device/scripts/whatis.py` says `05c6:9008`. It leaves this mode when the power is taken off.
4. Volume down alone gives Lenovo's own fastboot, which is locked. Nothing is to be gained there.
5. Read the partition table, then copy all of the storage, before anything else. The loader `prog_emmc_firehose_8953_ddr.mbn` comes with Lenovo's software.

## Getting in

There is nothing to unlock. Lenovo's bootloader stays as it is and starts [lk2nd](https://github.com/msm8916-mainline/lk2nd), a second one, from the start-up partition. That is written in emergency mode with
[edl](https://github.com/bkerler/edl), or with Qualcomm's own tool on Windows.

- **Do not unlock the bootloader.** With `fastboot oem unlock-go` it is reported not to start any more.
- **Finished lk2nd images are reported to crash on it.** Others build it themselves, with `arm-none-eabi-gcc`.
- Too long in emergency mode without a transfer, and the transfer fails. Take the power off and start again.

**A way back:** the copy made before, or Lenovo's software of build 200628.084, written in the same mode. [Its thread](https://xdaforums.com/t/cd-18781y-lenovo-thinksmart-view-bootloader-firmware-zoom-teams-conversion-normal-android.4426029/) has
it. People do this as the usual first step, to start from a known state.

## What to expect of the hardware

From its [board file](https://github.com/msm8953-mainline/linux/blob/7.1.3/main/arch/arm64/boot/dts/qcom/apq8053-lenovo-cd-18781y.dts), which others start it with:

- **Screen:** 800 by 1280, upright, in a device that stands on its long side. Which way is up is reported as landscape turned by 180 degrees.
- **Touch:** one of two chips, Himax HX83100A or FocalTech FT8201. Both are switched off in the file: the bootloader has to say which one it is.
- **Speaker:** a TAS5782M amplifier on the fourth sound bus (`QUATERNARY_MI2S_RX`), with its own 20 volts. It wants a file with its settings, named `lenovo_cd-18781y`: Lenovo's, so it is taken
  from the unit and never put in this repository.
- **Microphones:** two, digital. The slide cuts them in hardware; software sees it as a switch (`SW_MICROPHONE_INSERT`) and cannot undo it.
- **Light sensor, a danger:** the board file leaves the VCNL4200 switched off, because its driver turned the infrared LED on at full power and never off again. **Do not switch it on before that is
  solved.** Others say they use it, so a way exists.
- **Movement:** a BMA253. The sensors are driven by hand over two pins, as the chip's own bus is closed.
- **Wi-Fi:** QCA9379. It dropped out at full bus speed, so the file sets 177 MHz. Others switch power saving off, or it leaves the network for hours.
- **No power button and no battery.** The volume buttons can wake it.
- **A console** comes out of the USB-C plug, on the pins A5/B5 and A8/B8.

## Nobody knows yet

- The size of its storage, its partitions, and where settings can live.
- Whether the graphics part draws fast enough for a dashboard. Some report that it draws in software only.
- How well two microphones hear across a room with Igor's own sound cancelling.

## Sources

- [The board file](https://github.com/msm8953-mainline/linux/blob/7.1.3/main/arch/arm64/boot/dts/qcom/apq8053-lenovo-cd-18781y.dts), by Felix Kaechele, read 2026-12-31. The best source here.
- [Writing Android to it, step by step](https://github.com/pgale/lineage_15.1_Installation_TSV), read 2026-12-31. The author runs seven.
- Home Assistant's forum: [the device](https://community.home-assistant.io/t/is-this-the-perfect-standalone-tablet-for-ha/658422) and [Linux on it](https://community.home-assistant.io/t/lenovo-thinksmart-view-rom-os-development/676324).
- [postmarketOS on it](https://wiki.postmarketos.org/wiki/Lenovo_ThinkSmart_View_(lenovo-cd-18781y)). It keeps programs out, so only a search result was read: open it in a browser.
