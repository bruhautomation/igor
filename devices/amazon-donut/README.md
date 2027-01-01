# Amazon Echo Dot, 3rd generation, 2018 board

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. It is the sibling of the [2019 board](../amazon-crumpet), and easier to get into.

**What it can cost:** everything on it is erased and it no longer works with Alexa. The base has to come off, and three pads inside are connected by soldering or with spring pins. **Never connect five volts.** A write to the wrong place can break it for good. Others have put Amazon's software back on it.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Echo Dot here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the model number: **D9N29T**. C78MP8 is the 2019 board, and the one with a clock is a third one.
2. Unlock it, as the notes say, and start its recovery system.
3. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
4. Start Igor from memory with the unit's own kernel, as on the Echo Dot 2. Mind the traps with the speaker: they crash the kernel.
5. Go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
