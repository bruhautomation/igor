# Amazon Echo, 2nd generation (2017)

The cylinder with a ring of twelve lights and a cover that comes off. Igor replaces Amazon's software, all of it.

**Put Igor on it:** this one has to be opened first, [as its guide says](install.md). Then open this repository in
[Claude Code](https://claude.com/claude-code) and say *"Install Igor on the Echo I plugged in"*, or run `python install.py`.

| Part | Works | Notes |
|---|---|---|
| Seven microphones | Not tested | They are found and start |
| Speaker | Yes | With the maker's own sound filter, read from the unit. Heard by a microphone in the same room |
| Light ring | Yes | Every color and movement can be chosen |
| Volume and action buttons | Yes | Each can be given other jobs. The action button is not tested |
| Microphone button | Yes | |
| Wi-Fi | Yes | WPA2. WPA3 does not work |
| Light sensor | Yes | Night mode can go by it |
| Bluetooth | No | |

One is in use, since December 2026. Nobody has pressed the real buttons in a test yet: the volume buttons were tested by sending their
signals.

## What to know

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- It has to be opened, and three pads inside connected by soldering or with spring pins. **Never connect five volts.**
- **Never go back to Fire OS 5 or an older unlock afterwards.** It destroys the device for good.
- If Igor does not run on it, the Echo goes back to what it had before, by itself. The same holds for every update.

What the chip needs is in its [notes](../../chips/mt8163/notes.md).
