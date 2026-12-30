<picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/openigor-dark.svg"><img src="docs/logo/openigor.svg" alt="OpenIgor" height="72"></picture>

*Bring your old hardware back to life.*

A Home Assistant voice assistant and wall panel system for hardware people already own: Echos, old tablets,
old PCs and smart displays.

**What makes it different:** adding a new device is the main feature. A device is a folder, not a change to the
program, and a Claude skill walks anyone through adding one.

**The name:** Igor is the lab assistant who helps bring something to life from spare parts.

**Inspired by [TECHO5](https://github.com/HuskerMinion/techo5)**, the project that first gave old Echos a second
life with Home Assistant. OpenIgor is its own program and not a fork, but it learned from TECHO5 how these devices
work, and [NOTICE](NOTICE) lists the parts that come from it.

## What it does

- **Voice:** wake words on the device, Home Assistant's Assist behind them, hears you over its own music
- **Wake words of your own:** record a phrase on your devices, [train it](docs/WAKE-WORDS.md) on a PC at home, and all of them
  listen for it
- **Panel:** clock, weather, media, timers, and pages for each room with lights, climate, music, calendars and live
  cameras, which you make in an editor by dragging things into place
- **Intercom:** talk from one device to another, or to all of them; when several hear you, only the closest answers
- **Music:** a Music Assistant player that keeps time with the others, on every device with a speaker
- **Night and battery care:** dim, warm and quiet after dark; a charge limit for tablets that stay plugged in
- **Screensavers:** photos from Home Assistant, clocks, or dark, with every detail in the settings
- **Hardware is yours to assign:** each button has a job for a press, a double press and a hold, and Home
  Assistant hears about all of them
- **Settings** on the device, on a web page and in Home Assistant, always the same ones
- **All devices at once:** the [Home Assistant app](homeassistant) adds new devices, updates them, edits their panels, and
  changes colors, lights and everything else on as many of them as you like
- **Gentle on old flash:** the system runs from memory and writes only when a setting changes

## Devices

| Device | Status |
|---|---|
| [Vizio XR6M10 tablet remote](devices/vizio-xr6m10) | Experimental: installed and in use |
| [Echo Dot, 2nd generation](devices/amazon-biscuit) | Experimental: installed and in use |
| [Echo, 2nd generation](devices/amazon-radar) | Described: not run yet |
| [Android tablets and phones](android), Android 7 and later | An app. Runs in emulators, not tried on a real device yet |
| [iPad and iPhone](ios), iPadOS and iOS 15 and later | The beginning of an app. Opens in simulators, not tried on a real device yet |
| [Echo Dot, 3rd generation (2019)](devices/amazon-crumpet) | Described: not run yet |
| [Echo Show 8, 2nd generation](devices/amazon-athena) | Described: not run yet |

*Described* means that the hardware is written down and the drivers for it are built and tested on a PC, and
that **nobody has started OpenIgor on one**. There is no installer for these yet. There are no ready images to download
for any device: each one's page says how to build its own.

## The Home Assistant app

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fbruhautomation%2Fopenigor)

Add this repository to Home Assistant's app store and install **OpenIgor**. It puts a page in the side bar where new
devices show up by themselves, and where you change one device or all of them together. More in
[its documentation](homeassistant/DOCS.md).

Devices still talk to Home Assistant through its own ESPHome integration, encrypted, so voice and every control keep
working when the app is stopped or not installed.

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
| `internal/ha`, `cast`, `web`, `kin` | Home Assistant, getting the panels, the web page, the other devices |
| `cmd/igorpanel`, `internal/panel`, `pages`, `homeassistant` | The Home Assistant app, with the panels and their editor |
| `internal/update`, `cmd/igorpack` | New versions over the network |
| `android` | The app for Android tablets and phones: Android does the hardware |
| `ios` | The app for iPad and iPhone: the program is a library in it |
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

Bluetooth, a finished app for iPad and iPhone ([where it stands](ios), [the plan](docs/IOS-PLAN.md)), ready images to download, installers for the other Echos, and a light sensor driver for
them.

## License

MIT for our code, see [LICENSE](LICENSE). What others made keeps its own license, see [NOTICE](NOTICE). The *Hey
Igor* wake word model is for personal, non-commercial use only.
