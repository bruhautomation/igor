# Amazon Echo Show 5, 1st generation

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is the one in the Echo Dot 2 and the Echo 2, on which Igor runs.

**What it can cost:** everything on it is erased, it no longer works with Alexa, and nobody describes a way back to Amazon's software. A write to the wrong place breaks it for good. Most can be unlocked over USB, without opening them. **One that still has its first bootloader, of 2019, cannot.**

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Echo Show 5 here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the model and the bootloader, as the notes say. Nothing is written.
2. Unlock it and start its recovery system. That is the point others have reached many times.
3. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
4. Decide on the kernel. The [notes](notes.md#nobody-knows-yet) say what there is to choose from.
5. Start Igor from memory, and go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
