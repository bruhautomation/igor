<picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/igor-dark.svg"><img src="docs/logo/igor.svg" alt="Igor" height="72"></picture>

*Bring your old hardware back to life.*

A Home Assistant voice assistant and wall panel system for hardware people already own: Echos, old tablets,
old PCs, smart displays and small voice devices.

**[Read the documentation](https://www.bruhautomation.com/igor/)** · [Quick Start](https://www.bruhautomation.com/igor/quickstart/) · [Devices and installing](https://www.bruhautomation.com/igor/devices/)

<img src="docs/pictures/igor.webp" alt="Three screens running Igor: a kitchen panel with scenes, a light slider, a fan and music, a clock over northern lights, and an upright home screen with a timer and music" width="100%">

## Get started

**With Claude, in one go.** Plug your device into your computer with a cable that carries data, open
[Claude Code](https://claude.com/claude-code), an assistant that works on your computer (it needs a Claude subscription), and paste this:

> Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.

Claude finds out which device it is, takes the maker's lock off with you if there is one, installs Igor, and stays until the device answers
in Home Assistant. It asks before anything is erased, and says so when it needs something from you, such as Python or a press of a button.

**An Echo with Amazon's software is locked, and the lock comes off first, once.** Claude does it with you; by yourself, follow the guide in
[the table below](#devices). This erases the Echo, and can break it for good if the power goes at the wrong moment.

**Without Claude, with one command.** With [Python](https://www.python.org/downloads/) (tick *Add to PATH*), [Git](https://git-scm.com/downloads),
and the unlocked device plugged in:

```
git clone https://github.com/bruhautomation/igor
cd igor
python install.py
```

It says which device it found, asks before it goes on, and for your Wi-Fi if the device knows none. Leave that empty and you choose it
on the device's touch screen, or with your phone. Then it saves what only that device has,
puts Igor on it, and waits until it runs. (`python3` on Mac and Linux.)

**Then Home Assistant.** Add the app, open **Igor** in the sidebar, choose the device's room and select **Add**. Without the app, the device shows
up under Settings, Devices & services.

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fbruhautomation%2Figor)

Igor is a whole system of its own. Nothing else has to be on the device first, and nothing of what was there stays. If Igor does not run, the
unlocked device goes back by itself to what it had right before.

## Devices

| | Device | It says | How to get in | Igor on it |
|:---:|---|---|---|---|
| <img src="docs/pictures/devices/amazon-biscuit.svg" alt="" width="64"> | **[Echo Dot](devices/amazon-biscuit)**<br>2nd generation, 2016 | RS03QR | [Unlock over USB](devices/amazon-biscuit/install.md) | In use |
| <img src="docs/pictures/devices/amazon-athena.svg" alt="" width="64"> | **[Echo Show 8](devices/amazon-athena)**<br>2nd generation, 2021 | A8H3N2 | [Unlock over USB](devices/amazon-athena/install.md) | In use |
| <img src="docs/pictures/devices/amazon-radar.svg" alt="" width="64"> | **[Echo](devices/amazon-radar)**<br>2nd generation, 2017 | XC56PY | [Open it for three contacts](devices/amazon-radar/install.md) | In use |
| <img src="docs/pictures/devices/nabucasa-voice-pe.svg" alt="" width="64"> | **[Voice Preview Edition](devices/nabucasa-voice-pe)**<br>Home Assistant, by Nabu Casa | | [No lock, over USB](devices/nabucasa-voice-pe/install.md) | New |
| <img src="docs/pictures/devices/vizio-xr6m10.svg" alt="" width="64"> | **[Vizio tablet remote](devices/vizio-xr6m10)**<br>6 inches | XR6M10 | [By hand](devices/vizio-xr6m10), no installer yet | In use |
| <img src="docs/pictures/devices/amazon-crumpet.svg" alt="" width="64"> | **[Echo Dot](devices/amazon-crumpet)**<br>3rd generation, 2019 | C78MP8 | No installer yet | Described: nobody has started Igor on one |
| <img src="docs/pictures/devices/lenovo-tb-x606f.svg" alt="" width="64"> | **[Lenovo Tab M10 FHD Plus](devices/lenovo-tb-x606f)**<br>2nd generation, 2020 | TB-X606F | [Unlock over USB](devices/lenovo-tb-x606f/first-try.md), and build it yourself | Runs on one since December 2026 |

### What works on which

| | Echo Dot 2 | Echo Show 8 | Echo 2 | Voice PE | Vizio |
|---|:---:|:---:|:---:|:---:|:---:|
| **Wake words and voice** | ● | ● | ● | ● | ● |
| **Speaker, music, chimes** | ● | ● | ● | ◐ | ● |
| **Screen with panels** | – | ● | – | – | ● |
| **Touch** | – | ● | – | – | ● |
| **Live video from cameras** | – | ● | – | – | ● |
| **Ring of lights** | ● | – | ● | ● | – |
| **Buttons you can assign** | ● | ● | ● | ◐ | ● |
| **Microphones off by a switch** | ● | ● | ● | ● | – |
| **Light sensor** | ● | ● | ● | – | ● |
| **Motion sensor** | – | – | – | – | ● |
| **Camera of its own** | – | ● | – | – | – |
| **Updates over Wi-Fi** | ● | ● | ● | ● | ● |
| **Setup over your phone** | ● | ◐ | ◐ | ◐ | ● |
| **Bluetooth for Home Assistant** | ● | ○ | ● | ○ | ● |
| **Music from a phone over Bluetooth** | ◐ | ○ | ◐ | ○ | ◐ |
| **Headphone jack** | ◐ | – | ○ | ◐ | – |

● works &nbsp;·&nbsp; ◐ there, not tested by hand yet &nbsp;·&nbsp; ○ does not work &nbsp;·&nbsp; – the device has none

All of this is new. Each device's page says what was tested on it, and what was not.

**Yours is not in the list?** A device is a folder, not a change to the program. Paste this into Claude
Code, with the device beside you:

> Clone https://github.com/bruhautomation/igor. I have an old tablet, can it run Igor? If it can, let's add it.

## What it does

- **Voice:** wake words on the device, Home Assistant's Assist behind them. When several devices hear you, only the closest answers
- **Wake words of your own:** record a phrase on your devices, [train it](docs/WAKE-WORDS.md) on a PC at home, and all of them
  listen for it
- **Live video on the device itself:** touch a camera and see it move. The device plays Home Assistant's stream with a decoder of its own,
  up to 1920x1080, without a browser in between
- **What's new**, one click on the version in the header: for the app and for every device
- **Panel:** clock, weather, media, timers, and pages for each room with lights, climate, music, calendars and cameras,
  which you make in an editor by dragging things into place
- **Eight home screens**, from one big clock to the weather, today's plan or the whole week
- **Sliders that follow your hand:** slide quickly for big steps, slowly for one percent at a time
- **Gestures:** taps and swipes with one to four fingers do what you choose, and two, three or four fingers that slide turn the volume or the
  brightness
- **Sound themes:** mechanical keys, felt piano, wood, kalimba, chimes or soft. One choice sets everything you hear, from a press to
  timers and the intercom. Any sound can be another one, or a file of your own
- **A start of its own:** two beats of a heart and two notes, with the picture on a screen or the ring of lights
- **Setup without a computer:** choose the Wi-Fi on the touch screen, or with your phone in a network the device opens by itself. Holding both
  volume buttons for twelve seconds erases it, to give it away or start over
- **Calendars:** Home Assistant's, as a month, a week or what is coming up, and as a screensaver
- **Intercom:** talk from one device to another, or to all of them, as loud and clear as a reply
- **Music:** a Music Assistant player that keeps time with the others, on every device with a speaker
- **Night mode:** dim, warm and quiet after dark
- **Made for tablets on a wall:** the battery's level on the home screen, a charge limit, and Restart and Power off in the settings
- **Screensavers:** photos from Home Assistant, clocks, or dark, with every detail in the settings
- **Hardware is yours to assign:** each button has a job for a press, a double press and a hold, and Home
  Assistant hears about all of them
- **Settings** on the device, on a web page and in Home Assistant, always the same ones; house settings say how every device
  should be, show what differs, and bring a device back with one click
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

## The Home Assistant app

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/settings-dark.webp"><img src="docs/pictures/settings-light.webp" alt="The app's page in Home Assistant: a list of devices with three chosen, a preview of their light ring in violet, and one change ready to apply" width="100%"></picture>

Add this repository to Home Assistant's app store and install **Igor**. It puts a page in the side bar where new
devices show up by themselves, and where you change one device or all of them together. More in
[its documentation](https://www.bruhautomation.com/igor/).

The panels for your rooms are made there too, by dragging things into place:

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/editor-dark.webp"><img src="docs/pictures/editor-light.webp" alt="The panel editor: a kitchen panel with one button selected, and its action, name, icon and color beside it" width="100%"></picture>

Devices talk to Home Assistant through its own ESPHome integration, encrypted, so voice and every control keep working when the
app is stopped or not installed. Photos, calendars and the weather come through the app, so there is no second sign-in and no key to
type. A device that was removed is added again with one touch.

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
| `devices`, `chips` | What is known of each device and chip, and what they need to start |
| `base` | The small system around the program: it starts the device, updates it, and goes back. `base/esp` is Igor as firmware, for devices that are no computers |
| `install.py`, `tools` | The installer, and what builds the images |
| `skills` | What Claude follows to install Igor and to add a device |

```
go test ./...                                   # on Linux, or in WSL
go run ./cmd/igorcheck devices/*
go run ./cmd/igord -sim 1280x720 -state /tmp/igor -models base/models -web :8099   # Igor in a browser window
tools/build amazon-biscuit out                  # an image for one kind of device
```

The documents: [DESIGN.md](docs/DESIGN.md), [DEVICE-FORMAT.md](docs/DEVICE-FORMAT.md),
[PORTING-SKILL.md](docs/PORTING-SKILL.md).

## Not there yet

Bluetooth on the Echo Show 8 and the Voice Preview Edition, apps to download for Android ([where it stands](android)) and for iPad and iPhone ([where it stands](ios)), and installers for the Vizio and for the Echo Dot of the 3rd generation.

## License

MIT for our code, see [LICENSE](LICENSE). What others made keeps its own license, see [NOTICE](NOTICE). The *Hey
Igor* wake word model is for personal, non-commercial use only.
