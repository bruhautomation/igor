# OpenIgor

A page in the side bar for all your OpenIgor devices.

## Adding a device

1. Put OpenIgor on the device and connect it to your Wi-Fi.
2. Open **OpenIgor** in the side bar. The device shows up under **New on your network**.
3. Choose its room and press **Add**. Home Assistant gives it an encryption key of its own.

Two devices look the same? Press **Find** and the one you mean lights up.

## Changing settings

Choose one device, several, or all of them on the left. Everything you change is collected first and sent when you
press **Apply**.

- Where the devices differ, it says what each has now. What you do not touch stays different.
- A setting that only some of the devices have is changed on those.
- **Copy settings from** takes everything from one device for the ones you chose, except its name, its room
  and whether its microphone is off.
- **Save as a set** keeps your changes under a name, to use again later.

The lights page shows what the ring will look like before you apply it.

## How it reaches the devices

The devices are in Home Assistant through its ESPHome integration, encrypted. That carries voice, sound and all
controls, and works without this app. For the settings, the app opens each device's own web page on your network with
the code that the device gives to Home Assistant. That page is not encrypted, so keep the devices on a network you
trust. Only administrators see the app.

## When a device is not reached

- **It does not answer:** it is off, or on a network Home Assistant cannot reach.
- **Its OpenIgor is too old for this panel:** update the device to 0.2.0 or newer.
- **Its address is not known:** Home Assistant has no connection to it at the moment.
