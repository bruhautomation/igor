# Amazon Echo, 2nd generation (2017)

The cylinder with a ring of twelve lights and a cover that comes off. Igor replaces Amazon's software, all of it.

**Put Igor on it:** this one has to be opened first, [as its guide says](install.md). Then open this repository in
an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and say *"Install Igor on the Echo I plugged in"*, or run `python install.py`.

| Part | Works | Notes |
|---|---|---|
| Seven microphones | Yes | Hears and answers. With loud music of its own: not measured yet |
| Speaker | Yes | With the maker's own sound filter, read from the unit. Heard by a microphone in the same room |
| Light ring | Yes | Every color and movement can be chosen |
| Volume and action buttons | Yes | Each can be given other jobs. |
| Microphone button | Yes | |
| Wi-Fi | Yes | WPA2. WPA3 does not work |
| Setup over your phone, factory reset | Not tested | The same chip as the Echo Dot, where it works |
| Light sensor | Yes | Night mode can go by it |
| Bluetooth | Yes | For Home Assistant: it hears the Bluetooth devices around it. Music from a phone is not tested |
| Headphone jack | No | |

One is in use, since December 2026.

## What to know

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- It has to be opened, and three pads inside connected by soldering or with spring pins. **Never connect five volts.**
- **Never go back to Fire OS 5 or an older unlock afterwards.** It destroys the device for good.
- If Igor does not run on it, the Echo goes back to what it had before, by itself. The same holds for every update.

What the chip needs is in its [notes](../../chips/mt8163/notes.md).
