# Home Assistant Voice Preview Edition

The small white square by Nabu Casa, with a dial in a ring of twelve lights. Igor is its firmware here: it is no computer, but a
microcontroller. It does what the other devices do, with the same settings, and is managed in the same app.

**New.** Music and the intercom have not been tested by hand yet.

**Put Igor on it:** plug it in, open this repository in an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and say *"Install Igor on the device I
plugged in"*, or run `python install.py`. [The guide](install.md) also says how to go back.

| Part | Works | Notes |
|---|---|---|
| Starts, Wi-Fi | Yes | 2.4 GHz only |
| Home Assistant | Yes | Encrypted, with the entities the other devices have |
| Its page and all settings | Yes | The same page as on every Igor |
| Two microphones, wake words | Yes | Tested with "Hey Igor" |
| Speaker | Yes | Spoken answers are tested; music and an alarm are not |
| Sounds | Yes | The six themes, and no sounds of your own |
| Ring of lights | Yes | Dark at rest, lit while it listens and thinks, red while the microphones are off |
| Button and dial | Yes | A press, a double press and a hold can each be given a job; only the press is tested |
| Mute slide | Yes | It cuts the microphones by itself, whatever the firmware does |
| Intercom | Not tested | |
| Updates over Wi-Fi | Yes | Tested from 0.5.0 to 0.9.0 |
| Setup over your phone | Not tested | It opens a network of its own after three minutes without one |
| Factory reset | Not tested | Hold the middle button for 15 seconds |
| Bluetooth for Home Assistant | Yes | Sensors and other devices nearby. No music from a phone. It turns itself off when it leaves too little memory to speak |

One runs Igor, since December 2026.

## What to know

- **Its old firmware and settings are erased.** The installer keeps a copy.
- There is no second system on it that could start instead. If something goes wrong, write it again over USB: that always works.
- Its wake words are recognized on the device. No sound leaves it before one is heard.
