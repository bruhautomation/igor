<picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/igor-dark.svg"><img src="docs/logo/igor.svg" alt="Igor" height="72"></picture>

*Bring your old hardware back to life.*

Igor turns an old Echo or tablet into a voice assistant and wall panel for Home Assistant. It replaces the maker's software. On an iPad or an
Android tablet, it is [an app](https://www.bruhautomation.com/igor/tablet-apps/) that erases nothing.

**[Documentation](https://www.bruhautomation.com/igor/)** · [Quick Start](https://www.bruhautomation.com/igor/quickstart/) · [Devices](https://www.bruhautomation.com/igor/devices/) · [What's new](https://www.bruhautomation.com/igor/changelog/)

<img src="docs/pictures/igor.webp" alt="Three screens running Igor: a clock over northern lights, a kitchen panel with scenes, two light sliders, music and the forecast, and an upright living room panel with a blind and the TV" width="100%">

- **It hears you without a cloud in between.** The device recognizes its wake word by itself, and Home Assistant's own assistant answers.
- **Every room gets its page.** Drag lights, scenes, cameras and music into place, and the screen changes within seconds.
- **One page for all devices.** Add them, set them up together and update them from Home Assistant's sidebar.
- **The rooms talk to each other.** Say *"Hey Igor, call the kitchen"*, or play the same music everywhere.
- **It looks after itself.** Igor is a whole system of its own, updates over Wi-Fi, and goes back by itself when an update does not work.

## Install

You need [a device Igor runs on](#devices), and Home Assistant OS or Supervised with a voice assistant that already works. Igor is young: read your
device's page first.

> [!WARNING]
> This erases the device, and an Echo no longer works with Alexa. An Echo also has to be unlocked once, which can break it for good if the
> power goes at the wrong moment. Keep it off the Wi-Fi until you begin: Amazon may update it to a version that cannot be unlocked.

**1. Put Igor on the device.** Plug it into your computer with a cable that carries data, open [Claude Code](https://claude.com/claude-code), and
paste this. Claude Code is an assistant that works on your computer; it needs a Claude subscription.

```text
Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.
```

Claude finds out which device it is, unlocks it with you if it has to, and stays until it answers in Home Assistant. It asks before anything is erased.

<details>
<summary><b>Without Claude</b></summary>
<br>

You need [Python](https://www.python.org/downloads/) (tick *Add to PATH*) and [Git](https://git-scm.com/downloads). Unlock an Echo first, with the guide in
[the table below](#devices). On Mac and Linux, write `python3`.

```sh
git clone https://github.com/bruhautomation/igor
cd igor
python install.py
```

It says which device it found and asks before it goes on.

</details>

**2. Add the app to Home Assistant.** Add this repository, install **Igor** from the app store, and select **Start**. It puts **Igor** in the sidebar.

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fbruhautomation%2Figor)

**3. Add the device.** Open **Igor**, choose the device's room under **New on your network**, and select **Add**. Then say *"Hey Igor, turn on the kitchen lights"*.

The [Quick Start](https://www.bruhautomation.com/igor/quickstart/) has every step, with pictures.

## Devices

| | Device | Model | How Igor gets on it | State |
|:---:|---|---|---|---|
| <img src="docs/pictures/devices/amazon-biscuit.svg" alt="" width="64"> | **[Echo Dot](devices/amazon-biscuit)**<br>2nd generation, 2016 | RS03QR | [Unlock over USB](devices/amazon-biscuit/install.md) | In use |
| <img src="docs/pictures/devices/amazon-athena.svg" alt="" width="64"> | **[Echo Show 8](devices/amazon-athena)**<br>2nd generation, 2021 | A8H3N2 | [Unlock over USB](devices/amazon-athena/install.md) | In use |
| <img src="docs/pictures/devices/amazon-radar.svg" alt="" width="64"> | **[Echo](devices/amazon-radar)**<br>2nd generation, 2017 | XC56PY | [Open it, three contacts](devices/amazon-radar/install.md) | In use |
| <img src="docs/pictures/devices/nabucasa-voice-pe.svg" alt="" width="64"> | **[Voice Preview Edition](devices/nabucasa-voice-pe)**<br>Home Assistant, by Nabu Casa | | [No lock, over USB](devices/nabucasa-voice-pe/install.md) | New |
| <img src="docs/pictures/devices/vizio-xr6m10.svg" alt="" width="64"> | **[Vizio tablet remote](devices/vizio-xr6m10)**<br>6 inches | XR6M10 | [Build it yourself](devices/vizio-xr6m10) | In use |
| <img src="docs/pictures/devices/lenovo-tb-x606f.svg" alt="" width="64"> | **[Lenovo Tab M10 FHD Plus](devices/lenovo-tb-x606f)**<br>2nd generation, 2020 | TB-X606F | [Unlock over USB, build it yourself](devices/lenovo-tb-x606f/first-try.md) | New |
| <img src="docs/pictures/devices/amazon-crumpet.svg" alt="" width="64"> | **[Echo Dot](devices/amazon-crumpet)**<br>3rd generation, 2019 | C78MP8 | No installer yet | Not started yet |

**[What works on which device](https://www.bruhautomation.com/igor/devices/#check-your-model)**: voice, live video, Bluetooth, sensors and the rest, side by side.

**Yours is not here?** Paste this into Claude Code with the device beside you. [Many more](docs/DEVICES.md) have notes to begin with.

```text
Clone https://github.com/bruhautomation/igor.
I have an old tablet, can it run Igor? If it can, let's add it.
```

## What it looks like

| | |
|:---:|:---:|
| <img src="docs/pictures/screen-home.webp" width="420" alt="The home screen: a large clock, the weather, a pasta timer and what is playing"><br>**Home screen**, in [eight styles](https://www.bruhautomation.com/igor/settings/#home-screen) | <img src="docs/pictures/screen-room.webp" width="420" alt="A living room panel with four scenes, a light slider, a blind and the TV"><br>**[Panels](https://www.bruhautomation.com/igor/panels/)** you arrange yourself |
| <img src="docs/pictures/screen-lights.webp" width="420" alt="A kitchen's lights as five sliders, each with a line for every 10%"><br>**[Sliders](https://www.bruhautomation.com/igor/settings/#sliders)** in big steps, and in exact ones with your finger to the side | <img src="docs/pictures/screen-day.webp" width="420" alt="The coming days from a calendar beside the weather for six days"><br>**Weather and [calendars](https://www.bruhautomation.com/igor/settings/#calendars)** from Home Assistant |
| <img src="docs/pictures/screen-voice.webp" width="420" alt="A spoken question about the weather and its answer, inside a glowing green edge"><br>**[Voice](https://www.bruhautomation.com/igor/voice/)**, also with a wake word of your own | <img src="docs/pictures/screen-intercom.webp" width="420" alt="A list of rooms to talk to, and one button for everyone"><br>**[Intercom](https://www.bruhautomation.com/igor/voice/#call-another-room)** to one room or all of them |
| <img src="docs/pictures/screen-stars.webp" width="420" alt="A night sky with the time and the weather in a corner"><br>**[Screensavers](https://www.bruhautomation.com/igor/settings/#screensavers)**, from your photos to a night sky | <img src="docs/pictures/screen-calendar-month.webp" width="420" alt="A month with colored events, and today's and tomorrow's beside it"><br>**The month**, the week, or what is coming up |

Igor drew these screens itself, with a made-up home.

### Make it yours

Igor's home screen, screensaver, colors and sounds can be your own. Tell your AI agent what you would like:

```text
Clone https://github.com/bruhautomation/igor.
Make me an Igor home screen with a large clock and our calendar, and put it on my Echo Show.
```

| | |
|:---:|:---:|
| [<img src="gallery/faces/poster/screenshot.png" width="420" alt="The time in large display type on warm paper, with an orange sun">](gallery/faces/poster/)<br>**[Poster](gallery/faces/poster/)** | [<img src="gallery/faces/rings/screenshot.png" width="420" alt="Seconds, minutes and hours as three rings, beside the weather and the next event">](gallery/faces/rings/)<br>**[Rings](gallery/faces/rings/)** |

**[See all faces, themes, sounds and panels →](gallery/README.md)** You can share yours there, with a screenshot.

### One page in Home Assistant

Choose one device, several or all of them, change what you like, see it in the preview, and select **Apply**.
[Changing settings →](https://www.bruhautomation.com/igor/settings/)

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/settings-dark.webp"><img src="docs/pictures/settings-light.webp" alt="The Igor page in Home Assistant: a list of devices with three chosen, a preview of their light ring in violet, and one change ready to apply" width="100%"></picture>

Panels are made there too. [Making a panel →](https://www.bruhautomation.com/igor/panels/)

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/pictures/editor-dark.webp"><img src="docs/pictures/editor-light.webp" alt="The panel editor: a kitchen panel with the Cooking button selected, and its action, name, icon and color beside it" width="100%"></picture>

## Status

Each device's page says what was tested on it and what was not. Not there yet:

- Bluetooth on the Echo Show 8
- Installers for the Vizio, the Lenovo and the Echo Dot of the 3rd generation
- The iPad and iPhone app in the App Store. [You sign it yourself](https://www.bruhautomation.com/igor/tablet-apps/#install-on-an-ipad-or-iphone) for now

Something does not work? See [Troubleshooting](https://www.bruhautomation.com/igor/reference/#troubleshooting), or [open an issue](https://github.com/bruhautomation/igor/issues).

## How it compares

Several free projects bring old Echos and tablets to Home Assistant. All of these recognize the wake word on the device, use Home Assistant's voice
assistants and play along with Music Assistant. Checked on January 1, 2027, in each project's own documentation and code; they change weekly.

✅ yes · 🟡 partly · ➖ no, or not in its documentation

| | Igor | [TECHO5](https://github.com/HuskerMinion/techo5) | [echo-dot-assist](https://github.com/Gamer92000/echo-dot-assist) | [EchoLocal](https://github.com/ygelfand/echolocal) | [EchoMuse](https://github.com/wilbowes/EchoMuse) | [Kiosk Satellite](https://github.com/jxlarrea/kiosk-satellite) | [LibreEcho](https://github.com/aslater3/LibreEcho) | [View Assist](https://github.com/dinki/View-Assist) |
|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| Echo and Echo Dot, 2nd generation | ✅ | ✅ | ✅ | 🟡 | ✅ | ✅ | ✅ | ➖ |
| Newer Echo Dots | ➖ | ✅ | ✅ | 🟡 | 🟡 | 🟡 | ➖ | ➖ |
| Echo Show 8, 2nd generation | ✅ | ✅ | ✅ | ✅ | ➖ | ✅ | ➖ | ➖ |
| Other Echo Shows | ➖ | ✅ | ✅ | ✅ | ➖ | ✅ | ➖ | 🟡 |
| Voice Preview Edition | ✅ | ➖ | ➖ | ➖ | ➖ | ➖ | ➖ | 🟡 |
| iPad and iPhone, as an app | ✅ | ➖ | ➖ | ➖ | ➖ | ➖ | ➖ | ➖ |
| Android tablets, as an app | ✅ | ✅ | ➖ | ➖ | ➖ | ✅ | ➖ | ✅ |
| Replaces Amazon's whole system | ✅ | ✅ | ➖ | ➖ | ✅ | 🟡 | ✅ | ➖ |
| Two wake words, two assistants | ✅ | ✅ | ✅ | ✅ | 🟡 | ✅ | 🟡 | ➖ |
| Its own pages, made in a visual editor | ✅ | 🟡 | ➖ | 🟡 | ➖ | ✅ | ➖ | ➖ |
| Your Home Assistant dashboards | ➖ | ✅ | 🟡 | ✅ | ➖ | ✅ | ➖ | ✅ |
| Live video from your cameras | ✅ | ✅ | ➖ | ✅ | ➖ | ✅ | ➖ | ✅ |
| Call another room | ✅ | ✅ | ✅ | ✅ | ➖ | ✅ | ➖ | ➖ |
| Wake-up alarms | ➖ | ✅ | ➖ | ✅ | ➖ | ✅ | ✅ | 🟡 |
| AirPlay | ➖ | ✅ | ➖ | 🟡 | ➖ | ✅ | ✅ | ➖ |
| All devices on one page | ✅ | 🟡 | 🟡 | ✅ | ✅ | ✅ | ➖ | 🟡 |
| Add-ons | ➖ | ✅ | 🟡 | ➖ | ➖ | ✅ | ➖ | 🟡 |
| Voice without Home Assistant | ➖ | ✅ | ➖ | 🟡 | ➖ | 🟡 | ✅ | ➖ |

Igor's iPad app is not in the App Store yet, and its Android app has been tested in emulators, not on a real tablet.

**Choose Igor** to draw each room's page yourself and manage every device from one page in Home Assistant, on a 2nd generation Echo, a Voice
Preview Edition, an iPad or an Android tablet.
**Choose another** for most other Echos, your existing dashboards, alarms, AirPlay or add-ons. Igor is also the youngest of them.

[The full comparison](https://www.bruhautomation.com/igor/compare/) has more features, notes on what "partly" means, and which one to choose when.
Something wrong here? [Open an issue](https://github.com/bruhautomation/igor/issues).

## Build it

Igor is written in Go. Each device is a folder with what is special about it, and the program is the same everywhere.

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

## License

MIT for our code, see [LICENSE](LICENSE). What others made keeps its own license, see [NOTICE](NOTICE). The *Hey
Igor* wake word model is for personal, non-commercial use only.
