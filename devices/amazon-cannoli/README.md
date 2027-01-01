# Amazon Echo Dot, 5th generation (2022)

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is a near relative of the Echo Dot 3's,
on which Igor runs.

**What it can cost:** the base has to come off, and wires go on pads under the foot, by soldering or with spring pins. **Never connect five volts.** The
unlock keeps Fire OS in one half of the Dot and adds a recovery system to the other, so it need not erase everything, but a write to the wrong place can break it for good. Others have put Amazon's software back on it.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Echo Dot here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the model number: **C2N6L4**. The Dot 5 with a clock and the Echo Pop share the chip but have their own ways in.
2. Connect the wires with the five volt one left off, and unlock it as the notes say; it writes a recovery system into the Dot's second half.
3. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
4. Start Igor from memory with a kernel that matches the unit, as on the Echo Dot 2.
5. Go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
