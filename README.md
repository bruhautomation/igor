# OpenIgor

*Bring your old hardware back to life.*

A Home Assistant voice assistant and wall panel system for hardware people already own: Echos, old tablets,
old PCs and smart displays.

**What makes it different:** adding a new device is the main feature. A device is a folder, not a change to the
program, and a Claude skill walks anyone through adding one.

**The name:** Igor is the lab assistant who helps bring something to life from spare parts.

## What it does

- **Voice:** wake words on the device, Home Assistant's Assist behind them, hears you over its own music
- **Panel:** clock, weather, media, timers, room pages with lights, climate and live cameras, turned with a swipe
- **Screensavers:** photos from Home Assistant, clocks, or dark, with every detail in the settings
- **Hardware is yours to assign:** each button has a job for a press, a double press and a hold, and Home
  Assistant hears about all of them
- **Settings** on the device, on a web page and in Home Assistant, always the same ones
- **Gentle on old flash:** the system runs from memory and writes only when a setting changes

## Devices

| Device | Status |
|---|---|
| [Vizio XR6M10 tablet remote](devices/vizio-xr6m10) | Experimental: installed and in use |
| [Echo Dot, 2nd generation](devices/amazon-biscuit) | Described: not run yet |
| [Echo, 2nd generation](devices/amazon-radar) | Described: not run yet |
| [Echo Dot, 3rd generation (2019)](devices/amazon-crumpet) | Described: not run yet |
| [Echo Show 8, 2nd generation](devices/amazon-athena) | Described: not run yet |

*Described* means that the hardware is written down and the drivers for it are built and tested on a PC, and
that **nobody has started OpenIgor on one**. There is no installer for these yet.

## Add yours

Open this repository in Claude Code and say: *"I have an old tablet, can it run this?"* The skill is in
[skills/add-a-device](skills/add-a-device/SKILL.md).

## How it is built

| Folder | What is in it |
|---|---|
| `cmd/igord` | The program. One file on the device |
| `internal/hw` | The list of things a device can offer, and the standard drivers for them |
| `internal/ui`, `surface`, `paint` | The screens |
| `internal/voice`, `audio` | Listening and sound |
| `internal/ha`, `cast`, `web` | Home Assistant, room pages, the web page |
| `devices`, `chips` | What is known of each device and chip |
| `base`, `tools` | The small system around the program, and how it is built |

```
go test ./...                                   # on Linux, or in WSL
go run ./cmd/igorcheck devices/*
go run ./cmd/igord -sim 1280x720 -state /tmp/igor -models base/models -web :8099
```

The documents: [DESIGN.md](docs/DESIGN.md), [DEVICE-FORMAT.md](docs/DEVICE-FORMAT.md),
[PORTING-SKILL.md](docs/PORTING-SKILL.md).

## Not there yet

Updates over the network, Bluetooth, the Android app, installers for the Echos, and a light sensor driver for
them.

## License

MIT for our code, see [LICENSE](LICENSE). What others made keeps its own license, see [NOTICE](NOTICE).
