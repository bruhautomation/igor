# Home Assistant Voice Preview Edition

The small white square by Nabu Casa, with a dial in a ring of twelve lights. Igor is its firmware here: it is no computer, but a
microcontroller. It does what the other devices do, with the same settings, and is managed in the same app.

**Not ready for daily use.** In Igor 0.5.0 it does not hear, and its ring stays white. Both are being worked on.

**Put Igor on it:** plug it in, open this repository in [Claude Code](https://claude.com/claude-code) and say *"Install Igor on the device I
plugged in"*, or run `python install.py`. [The guide](install.md) also says how to go back.

| Part | Works | Notes |
|---|---|---|
| Starts, Wi-Fi | Yes | 2.4 GHz only |
| Home Assistant | Yes | Encrypted, with the entities the other devices have |
| Its page and all settings | Yes | The same page as on every Igor |
| Two microphones, wake words | **No** | It does not hear in 0.5.0 |
| Speaker, music, chimes | Not tested | |
| Ring of lights | **No** | It stays white in 0.5.0 |
| Button and dial | Yes | A press, a double press and a hold can each be given a job; only the press is tested |
| Mute slide | Not tested | It cuts the microphones by itself, whatever the firmware does |
| Intercom | Not tested | |
| Updates over Wi-Fi | Not tested | |
| Bluetooth | No | |

One runs Igor, since December 2026.

## What to know

- **Its old firmware and settings are erased.** The installer keeps a copy.
- There is no second system on it that could start instead. If something goes wrong, write it again over USB: that always works.
- Its wake words are recognized on the device. No sound leaves it before one is heard.
