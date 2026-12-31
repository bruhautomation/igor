# Notes: ESP32-S3-BOX-3

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** It has the chip of the Voice PE, so Igor's ESP firmware (`base/esp`) is the starting point. The wiring is in
`firmware.yaml`, from Espressif's own voice config. The one real question is echo cancelling without the Voice PE's extra chip.

Every fact here is *reported*, from published configs, not from a unit.

## Look first, change nothing

1. **Which BOX is it?** The BOX-3 (and 3B, the same main unit). Not the earlier BOX or BOX-Lite: on those the sound word-clock and the backlight are on the other pin each (47 and 45, the other way round), so a build for one is wrong for the other.
2. Plug USB into the box itself, not into its dock.
3. **Copy its firmware before writing:** `esptool read-flash 0 ALL box3-stock.bin`. That, or Espressif's own image, is the way back. Ask first (see `chips/esp32s3/notes.md`): `esptool get-security-info`, and never write an eFuse.

## Getting in

There is no lock. The chip's first program cannot be overwritten, so it can always be written again over USB: hold BOOT (GPIO0) while it gets power if it does not go there by itself.

## What to expect of the hardware

- See `firmware.yaml` for every pin. Two microphones (an ES7210), one speaker channel (an ES8311), a 320 by 240 SPI screen with touch.
- **The screen controller and the touch chip vary by batch** (ST7789 or ILI9341; TT21100 or GT911). The firmware has to find out which at run time, not assume.
- 16 MB of flash (room for two versions side by side) and 16 MB of PSRAM (plenty). The earlier BOX has 8 MB of PSRAM.
- **No extra chip for the microphones.** The Voice PE has an XMOS chip that takes the device's own sound out of what it hears; the BOX-3 does not. Igor's firmware has to do that itself, or the speaker stays quiet while it listens. Others show a software way
  (a speaker loopback into a third input, with SpeexDSP) on a near-identical board; whether Igor can is the open question.

## Nobody knows yet

- Whether Igor's firmware cancels its own echo well enough without the XMOS chip.
- Whether one build can tell the screen and touch batches apart cleanly.
- How much of the 16 MB of flash Igor's two update slots and the wake words really need.

## Sources

- [Espressif's own ESPHome voice config](https://github.com/esphome/wake-word-voice-assistants), read 2026-12-31: every pin in `firmware.yaml`.
- [Espressif's board support package](https://github.com/espressif/esp-bsp/tree/master/bsp/esp-box-3) and [the hardware](https://github.com/espressif/esp-box): the screen and touch that vary by batch.
- A [community voice project with software echo cancelling](https://github.com/MichalZaniewicz/esphome-waveshare-esp32-s3-audio-va) on a near-identical board, read 2026-12-31.
