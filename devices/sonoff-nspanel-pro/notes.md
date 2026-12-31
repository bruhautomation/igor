# Notes: Sonoff NSPanel Pro

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** An open system with a current Linux runs on it, so the hardware holds no secret. Next: the
owner's decision on developer mode, then the copy.

Every fact here is *reported*: measured by PanelOS's author on one panel with Sonoff's software 3.0.0.

## Look first, change nothing

1. **Mains voltage is behind it.** Work on it only with the fuse off, and the front taken off the wall part. The front itself has low voltage only.
2. The size: this is about the **square one, 86 by 86 mm**. The 120 mm one, the second generation and look-alikes of other brands with a board marked `ST-PX30-T6E` have the same chip and other software. Do not carry anything over.
   The plain "NSPanel" without "Pro" is something else altogether: an ESP32.
3. **ADB is off.** It is switched on in the eWeLink app: the panel's settings, tap *Device ID* about eight times, then *Developer mode*, *ADB*. **Sonoff's updates end with that, for good.** Tell the person before, and let them do it.
4. Then `adb connect` with the panel's address, and `python skills/add-a-device/scripts/whatis.py`. `su` has to work as well.
5. Copy every partition before anything is written. The copy holds this panel's keys and addresses, and fits no other.

## Getting in

No lock has to be broken. PanelOS writes its system to `recovery`, over the network, and a note in `misc` tells Sonoff's bootloader to start from there. While Android is still there, it writes its own `recovery` back each time it starts.

If it does not start any more: open it (two screws in the upper corners of the back, pry from the notch on top, five small screws), hold **BOOT** and plug a cable into the small **OTG** port. It then answers to
[rkdeveloptool](https://github.com/rockchip-linux/rkdeveloptool) as `2207:330d`. Writing the copy of `misc` back is enough to start Android again. This needs Sonoff's bootloader unharmed, so **never write `uboot` or `trust`**.

- A computer's USB port is enough for that mode, but not to start it: then it hangs at the logo. Use a charger of 2 A, or a powered hub.
- The pads marked RX and TX belong to the Zigbee part, not to a console. There is no console to be reached.

## What to expect of the hardware

| Part | |
|---|---|
| Screen | 480 by 480, ST7701S over DSI. The kernel's `panel-sitronix-st7701` with an entry of its own |
| Touch | Hynitron CST226SE, bus 1, `0x5a`. The kernel's `hynitron_cstxxx` drops touches held long and in the corners: some frames come with an old status |
| Speaker | through the RK809 power chip on I2S1. Its input is not a microphone but what the speaker plays, good for cancelling the echo |
| Microphones | two, digital, on the PDM part, data line 1 |
| Light, proximity | STK3x3x, bus 2, `0x47` |
| Wi-Fi, Bluetooth | RTL8723DS, with `rtw88`. 2.4 GHz only |
| Zigbee | EFR32MG21 on a serial port, with its own software. Igor has no use for it yet |
| Graphics | Mali-G31, `panfrost` |

The storage has about 7.3 GB. `recovery` has 64 MB, `userdata` about 3.5 GB.

## Nobody knows yet

- Whether Sonoff's versions after 3.0.0 change any of this.
- What a browser is like on this chip and this small a screen. PanelOS draws everything itself for speed.
- Whether the 120 mm one and the second generation differ in more than the screen.

## Sources

- [PanelOS](https://github.com/lauden-io/PanelOS), read 2026-12-31: [hardware](https://github.com/lauden-io/PanelOS/blob/main/docs/hardware.md), [installing](https://github.com/lauden-io/PanelOS/blob/main/docs/install.md), [going back](https://github.com/lauden-io/PanelOS/blob/main/docs/restore.md). Its licence is AGPL-3.0: learn from it, copy nothing.
- [Pictures of the inside, by blakadder](https://blakadder.com/nspanel-pro-sideload/), 2022.
- [Kernel source published by the maker](https://github.com/itead/NSPro_Kernel).
