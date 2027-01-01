# Amazon Echo Dot, 2nd generation (2016)

The small round Echo with a flat top and a ring of twelve lights. Igor replaces Amazon's software, all of it.

**Put Igor on it:** plug it into your computer, open this repository in an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and say
*"Install Igor on the Echo Dot I plugged in."* Or do it yourself: [take the lock off, once](install.md), then `python install.py`.

| Part | Works | Notes |
|---|---|---|
| Seven microphones | Yes | Hears the wake word. With loud music of its own: not measured yet |
| Speaker | Yes | |
| Light ring | Yes | Every color and movement can be chosen |
| Volume and action buttons | Yes | Each can be given other jobs |
| Microphone button | Yes | It cuts the microphones itself |
| Wi-Fi | Yes | WPA2. WPA3 does not work |
| Setup over your phone, factory reset | Yes | Tested with another device in the place of the phone, and a program that held the buttons |
| Bluetooth | Yes | Hears sensors for Home Assistant and connects to them. A phone can play music here: tested with another device as the phone, not with a real one yet |
| Light sensor | Yes | Night mode can go by it. Tested on the unit with the TSL2584 so far, in the dark |
| Headphone jack | Not tested | What is plugged in should play instead of the speaker. The switch was tried, nobody has listened yet |

It uses about 25 MB of its 512 MB of memory, and answers about 20 seconds after it starts.

Three are in use, since December 2026.

## What to know

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- No soldering and no opening. The unlock works over the outside USB socket.
- **Never go back to Fire OS 5 or an older unlock afterwards.** It destroys the device for good.
- If Igor does not run on it, the Echo goes back to what it had before, by itself. The same holds for every update.

What the chip needs is in its [notes](../../chips/mt8163/notes.md).
