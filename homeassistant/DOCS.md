# OpenIgor

A page in the side bar for all your OpenIgor devices.

## Adding a device

1. Put OpenIgor on the device and connect it to your Wi-Fi. A device that runs TECHO5 can
   [move over Wi-Fi](https://github.com/bruhautomation/openigor/blob/main/docs/MOVING-FROM-TECHO5.md).
2. Open **Igor** in the side bar. The device shows up under **New on your network**.
3. Choose its room and press **Add**. Home Assistant gives it an encryption key of its own.

Two devices look the same? Press **Find** and the one you mean lights up.

## Changing settings

Choose one device, several, or all of them. Everything you change is collected first and sent when you press
**Apply**.

- The small **i** beside a setting says what it does.
- Settings are in sections: those that all the chosen devices have, then those only some have, such as devices with a
  screen or with a light ring.
- **Mixed** means that the devices differ. What you do not touch stays different. The small button beside a setting opens
  it for each device by itself.
- **Save as a set** keeps your changes under a name, to use again later.

The preview shows screensavers, clocks, night and the light ring as they will look. Click it for full size.

**About** has each device's name and room, which change in Home Assistant too, its version, and updates.

## Sensors

**Sensors** shows what each device measures right now: light, how it is held, battery, temperatures inside it, sound, and
Wi-Fi. Under each sensor are the settings that use it.

## Night mode

Night mode starts at set times, at sunset, always, or when the room is dark. For the last, **Dark means below** is the
light, in lux, under which the room counts as dark. It has to stay that dark for as long as **Wait before changing** says.
It ends when the light has stayed at least 9 lux above that, or twice as bright if that is more, for as long. The
**Night** page shows the light in the room now, on a bar with the dark part marked, and says what changes at night.

## Voice

A device can listen for two wake words. Each has a **voice agent** of its own: one of the assistants you made in Home
Assistant under Settings, Voice assistants. With *"Hey Igor"* for one and *"Hey Jarvis"* for the other, each can answer with a
voice and a character of its own.

**Listening display** is what a screen shows while it listens, thinks and answers.

## Wake words

Under **Wake words** you make one of your own. Write the phrase, press **Record** and choose a device: it chimes, shows the
phrase, and records you saying it. Twenty recordings by everybody who will use it, from near and far, are a good start.
**Train** then hands them to a PC in your house, and the finished wake word goes to every device by itself. Choose it under
**Settings**, **Voice**. [What the PC needs, and how long it takes](https://github.com/bruhautomation/openigor/blob/main/docs/WAKE-WORDS.md).

The recordings are kept in this app, so they are part of Home Assistant's backups. **Delete** removes a wake word and its
recordings, and takes it off the devices.

## Panels

A panel is the pages a screen shows for a room. Open **Panels** at the top.

1. **New panel**, choose a room, and start with what is in it.
2. Drag things where you want them, and pull a corner to resize. They snap to each other. Hold Alt to place freely.
3. Add more under **Add from your home**: search for a light, a scene, a camera, and select it.
4. Select a part to change what a tap does, its name, its color, or when it shows.
5. **Save**, and choose the screens. They change within seconds.

**Upright** makes a second version of a page for a screen that hangs upright. Without one, the wide page is used.
**Edit as text** shows the whole layout, for what the editor has no button for, and to paste one from BRUH Cast.

A thing can only be worked from a panel in the ways the panel offers. New panels leave out locks and alarms: add them
yourself, where you want them.

## Intercom

The **Intercom** page of the settings says how each device starts a call, and lets you give it to a button or a swipe.
By voice it is *"Hey Igor, call the kitchen"* or *"Hey Igor, talk to everyone"*. Sound goes straight from device to
device, encrypted.

## Music

With Music Assistant, each device shows up there as a player by itself, and keeps time with the other players of a
group. If Music Assistant asks, allow it once. Whatever Music Assistant can play or receive reaches the devices this
way. An Echo Dot needs the 0.3.0 **system** for this. If a device is behind or ahead of other speakers, set **Play later
by** on the **Sound** page, or turn the player off there.

## Updates

This app brings its own version to the devices: press **Update** or **Update all**, or use Home Assistant's update page. A device tries the
new version, and goes back to the one before by itself when it does not start properly.

A whole new **system** for a device is built and signed on your own computer, since it holds files that cannot be
given away. Send it with **Install a system file**, under **About**.

## Batteries

A tablet on the wall is always plugged in, and a battery that is kept full ages fast. The **Battery** page
pauses charging while the battery is warm. On a device that can run from the cable meanwhile, it also sets where
charging stops and starts again. The Vizio remote cannot, so its charger holds the battery at about 80% instead. The device's own safety limits always hold,
whatever is set here, and a battery that is low is always charged.

An Android tablet or phone, or an iPad or iPhone, with OpenIgor's app decides about its charging by itself, and no app can change that. For
those, the page offers a **smart plug** instead: choose the plug the charger is in and two levels, and it makes an automation
in Home Assistant that turns the plug on below the one and off above the other. If the device says nothing for ten
minutes, the plug is turned on. You find the automation in Home Assistant's own list, and **Remove** takes it away.

## brAIn

With brAIn installed as well, you can ask it to change settings, rooms and panels. It uses a key this app makes for
itself, shown as `brain_key` in the app's configuration. Nothing here needs brAIn.

## How it reaches the devices

The devices are in Home Assistant through its ESPHome integration, encrypted. That carries voice, sound and all
controls, and works without this app. For the settings, the app opens each device's own web page on your network with
the code that the device gives to Home Assistant. That page is not encrypted, so keep the devices on a network you
trust. Only administrators see the app.

The screens get their panels from this app at port 8098, each with a key of its own.

## When a device is not reached

- **It does not answer:** it is off, or on a network Home Assistant cannot reach.
- **Its OpenIgor is too old for this panel:** put a newer OpenIgor on the device.
- **Its address is not known:** Home Assistant has no connection to it at the moment.
