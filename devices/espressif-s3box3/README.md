# Espressif ESP32-S3-BOX-3

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. It has the very chip of the Home Assistant Voice PE, on which Igor runs as firmware, so the way is the shortest of all.

**What it can cost:** the maker's firmware is replaced and the Wi-Fi it knew is forgotten. A copy can be made first over USB, and is the way back. Nothing is opened.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an ESP32-S3-BOX-3 here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Make sure it is the BOX-3, not the earlier BOX or BOX-Lite: two sound pins are swapped, so the build differs.
2. Copy its firmware over USB with esptool, the way back.
3. Build Igor's ESP firmware for it, the same as for the Voice PE (`base/esp`), with this device's wiring.
4. Write it over USB and go through the hardware.
5. Settle whether it can cancel its own echo without the Voice PE's extra chip. The notes say what others found.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
