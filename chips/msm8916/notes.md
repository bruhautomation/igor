# Qualcomm MSM8916 and APQ8016

What holds for every device with this chip. All of it was measured on two tablets.

## Starting

- **lk2nd** is a second bootloader that takes the place of Android's `boot` partition. It reads
  `extlinux/extlinux.conf` from an ext2 partition and gives a working fastboot (USB 18d1:d00d).
- **`fastboot boot` starts a system from memory** and leaves storage alone. Do every first try that way.
- Give the device tree spare room (`dtc -p 16384`), or lk2nd cannot add the fourth processor core.
- Put the memory system at 0x84000000. The first picture is at 0x83200000, and a large system overwrites it.
- lk2nd needs an entry for the exact model, or the screen it should use stays unknown.

## Emergency mode

- It answers on USB as 05c6:9008 and needs a loader file made for this chip by the device's maker. The
  owner takes it from the maker's own update package. We never share it.
- On Windows it needs Google's signed WinUSB driver. Set `PYTHONUTF8=1` first, or the tool's progress bar
  stops it in the middle of a write.
- `adb reboot edl` often does nothing. Look up the way in for the exact model.

## Wi-Fi

- **The radio's type must be right.** With `qcom,wcn3620` where a `qcom,wcn3660b` is fitted, loading the
  calibration hangs.
- **The calibration file starts with 4 bytes that must be skipped.** Kernel 6.12.1 sends them too, and
  everything after is shifted. Small pings still pass, and long packets the device sends are lost. Skipping
  them took a 4 MB upload from hopeless to 2 seconds.
- Each unit has a calibration of its own. Save it before anything is erased.
- "expected cold boot completion" in the log is harmless.
- Turn power saving off. On 5 GHz nothing passes for 4 to 50 seconds after joining, and on channel 161 nothing at all: it joins and never
  gets an address. So its devices say `prefer: 2.4GHz`.

## Charging

- **The charger needs its "startup done" bit** (register 0x1642). lk2nd's fastboot sets it, so charging works
  after `fastboot boot` and fails after a normal start. **Always test charging after a normal start.**
- **With charging paused the device runs from its battery**, cable or not. A pause at 80% therefore wears the battery
  up and down all day. Hold it at a lower voltage instead (`voltage-max-design-microvolt`, 4.0 V at least): there the
  charger carries the device.
- The current limit covers the running device as well. At 360 mA nothing was left for the battery.
- The driver knows nothing of temperature. `battery` in this folder watches it from outside, and stops
  outside the limits in the device's `device.env`.

## Sound

- It goes straight to the chip's own sound block. No modem firmware is needed.
- Without `qcom,micbias1-ext-cap` a 5.3 kHz whistle covers the microphone.
- The sound card appears some seconds after the rest.
- **The way out:** `RX1 MIX1 INP1` = RX1 and `RX2 MIX1 INP1` = RX2, then `HPHL` and `HPHR` = Switch for the
  headphone outputs. Whether the speaker hangs on those or on the chip's own `SPK` output differs by device.
- **The way in:** `DEC1 MUX` = ADC1, `ADC1 Volume`, `TX1 Digital Volume` = 84, which is 0 dB.
- More than 6 on `ADC1 Volume` distorts when the device's own speaker plays.

## USB

- It needs `extcon = <&pm8916_usbin>`, or the cable is not noticed.
