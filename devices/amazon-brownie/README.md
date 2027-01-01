# Amazon Echo Dot, 4th generation (2020)

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is a near relative of the Echo Dot 3's,
on which Igor runs.

**What it can cost:** everything on it is erased and it no longer works with Alexa. The base has to come off, and wires go on pads under the foot, by
soldering or with spring pins. **One pad carries twelve volts: cover it first, or the board can be destroyed. Never connect five volts.** A write to the wrong place can break it for good. Others have put Amazon's software back on it.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Echo Dot here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the model number: **B7W64E**. The Dot with a clock on its front is the same board; the Echo of 2020 shares the chip.
2. Cover the 12 volt pad, connect the wires, and unlock it as the notes say; start its recovery system.
3. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
4. Start Igor from memory with the unit's own kernel, as on the Echo Dot 2. Mind the amplifier and microphone traps: they crash the kernel or leave it silent.
5. Go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
