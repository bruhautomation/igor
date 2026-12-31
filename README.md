<picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/igor-dark.svg"><img src="docs/logo/igor.svg" alt="Igor" height="72"></picture>

*Bring your old hardware back to life.*

A Home Assistant voice assistant and wall panel system for hardware people already own: Echos, old tablets,
old PCs and smart displays.

**[Read the documentation](https://www.bruhautomation.com/igor/)** · [Quick Start](https://www.bruhautomation.com/igor/quickstart/) · [Devices and installing](https://www.bruhautomation.com/igor/devices/)

<img src="docs/pictures/igor.webp" alt="Three screens running Igor: a kitchen panel with scenes, a light slider, a fan and music, a clock over northern lights, and an upright home screen with a timer and music" width="100%">

**What makes it different:** adding a new device is the main feature. A device is a folder, not a change to the
program, and a Claude skill walks anyone through adding one.

**The name:** Igor is the lab assistant who helps bring something to life from spare parts.

**Inspired by [TECHO5](https://github.com/HuskerMinion/techo5)**, the project that first gave old Echos a second
life with Home Assistant. Igor is its own program and not a fork, but it learned from TECHO5 how these devices
work, and [NOTICE](NOTICE) lists the parts that come from it.

## What it does

- **Voice:** wake words on the device, Home Assistant's Assist behind them, hears you over its own music
- **Wake words of your own:** record a phrase on your devices, [train it](docs/WAKE-WORDS.md) on a PC at home, and all of them
  listen for it
- **Panel:** clock, weather, media, timers, and pages for each room with lights, climate, music, calendars and live
  cameras, which you make in an editor by dragging things into place
- **Calendars:** Home Assistant's, as a month, a week or what is coming up, and as a screensaver
- **Intercom:** talk from one device to another, or to all of them; when several hear you, only the closest answers
- **Music:** a Music Assistant player that keeps time with the others, on every device with a speaker
- **Night and battery care:** dim, warm and quiet after dark; a charge limit for tablets that stay plugged in
- **Screensavers:** photos from Home Assistant, clocks, or dark, with every detail in the settings
- **Hardware is yours to assign:** each button has a job for a press, a double press and a hold, and Home
  Assistant hears about all of them
- **Settings** on the device, on a web page and in Home Assistant, always the same ones; house settings say how every device
  should be, and mark the ones that differ
- **All devices at once:** the [Home Assistant app](homeassistant) adds new devices, updates them, edits their panels, and
  changes colors, lights and everything else on as many of them as you like
- **Gentle on old flash:** the system runs from memory and writes only when a setting changes

## What it looks like

| | |
|:---:|:---:|
| <img src="docs/pictures/screen-home.webp" alt="The home screen: a large clock, the weather, a pasta timer and what is playing"><br>**Home screen** with the clock, timers and music | <img src="docs/pictures/screen-room.webp" alt="A living room panel with four scenes, a light slider, a blind and the TV"><br>**Room panels** you arrange yourself |
| <img src="docs/pictures/screen-lights.webp" alt="A kitchen's lights as five sliders, with four shades of white below"><br>**Lights**, all together or one by one | <img src="docs/pictures/screen-day.webp" alt="The weather for five days above the calendar for the next four"><br>**Weather and calendars** from Home Assistant |
| <img src="docs/pictures/screen-voice.webp" alt="A spoken question about the weather and its answer, inside a glowing green edge"><br>**Voice** through Home Assistant's Assist | <img src="docs/pictures/screen-intercom.webp" alt="A list of rooms to talk to, and one button for everyone"><br>**Intercom** to one room or all of them |
| <img src="docs/pictures/screen-stars.webp" alt="A night sky with the time and the weather in a corner"><br>**Screensavers**, from photos to a night sky | <img src="docs/pictures/screen-controls.webp" alt="Brightness, volume, microphone, night mode and other quick controls"><br>**Quick controls**, one swipe away |
| <img src="docs/pictures/screen-calendar-month.webp" alt="A month with colored events, and today's and tomorrow's beside it"><br>**Calendars** from Home Assistant, by the month | <img src="docs/pictures/screen-calendar-week.webp" alt="A week in seven columns with colored events"><br>**The week**, or what is coming up |

Igor drew these screens itself, with a made-up home.

## Devices

| Device | Status |
|---|---|
| [Vizio XR6M10 tablet remote](devices/vizio-xr6m10) | Experimental: installed and in use |
| [Echo Dot, 2nd generation](devices/amazon-biscuit) | Experimental: installed and in use |
| [Echo Show 8, 2nd generation](devices/amazon-athena) | Experimental: installed on one, touch and buttons not checked |
| [Echo, 2nd generation](devices/amazon-radar) | Experimental: installed on one, microphones not checked |
| [Echo Dot, 3rd generation (2019)](devices/amazon-crumpet) | Described: not run yet |

*Described* means that the hardware is written down and the drivers for it are built and tested on a PC, and
that **nobody has started Igor on one**. There is no installer for these yet. There are no ready images to download
for any device: each one's page says how to build its own.

## The Home Assistant app

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/settings-dark.webp"><img src="docs/pictures/settings-light.webp" alt="The app's page in Home Assistant: a list of devices with three chosen, a preview of their light ring in violet, and one change ready to apply" width="100%"></picture>

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fbruhautomation%2Figor)

Add this repository to Home Assistant's app store and install **Igor**. It puts a page in the side bar where new
devices show up by themselves, and where you change one device or all of them together. More in
[its documentation](https://www.bruhautomation.com/igor/).

The panels for your rooms are made there too, by dragging things into place:

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/editor-dark.webp"><img src="docs/pictures/editor-light.webp" alt="The panel editor: a kitchen panel with one button selected, and its action, name, icon and color beside it" width="100%"></picture>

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

Bluetooth, the Android and iPad apps, ready images to download, an installer for the Echo Dot of the 3rd generation, and the light
sensor of the Echo Dots.

## License

MIT for our code, see [LICENSE](LICENSE). What others made keeps its own license, see [NOTICE](NOTICE). The *Hey
Igor* wake word model is for personal, non-commercial use only.
