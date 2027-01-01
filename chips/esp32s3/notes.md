# ESP32-S3

A microcontroller with two cores, Wi-Fi and Bluetooth. It cannot run Linux, so it cannot run the program the
other devices run. Igor comes to it as firmware: `base/esp/components/igor`, on top of ESPHome.

## What it needs

- **8 MB of PSRAM.** The memory of the processor itself is 512 KB. Wake words, sound buffers and the page need
  more. A board with 2 MB, or with none, is too small.
- **16 MB of flash** for two versions side by side and 2 MB for wake words of the owner's own.
- **A second processor for the microphones** (an XMOS chip, say) or a speaker that is never loud: the firmware
  does not take the device's own sound out of what it hears.

## The way in, and back

- Its first program is in the chip and cannot be overwritten, so a device can always be written again over USB:
  hold BOOT (GPIO0) while it gets power if it does not go there by itself.
- That does not hold for a device whose maker burnt eFuses for secure boot or flash encryption. Ask before all
  else: `esptool --port PORT get-security-info`. Never write an eFuse.
- `esptool read-flash 0 ALL` copies all of it. 16 MB take about three minutes.
- With a USB plug of the chip's own (`303a:1001`), opening the port with DTR and RTS set can restart it.
