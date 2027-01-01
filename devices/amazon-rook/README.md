# Amazon Echo Spot, 1st generation

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is the one in the Echo Dot 2 and the Echo 2, on which Igor runs. Its round screen and its radio are its own.

**What it can cost:** everything on it is erased and it no longer works with Alexa. A write to the wrong place breaks it for good, more surely than on other Echos: this one has no second way in. It is unlocked over USB, without opening it, and others have put Amazon's software back on it. Many units have a screen that flickers or goes dark with age. Look at that first.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Echo Spot here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Is the screen steady, on Amazon's software, for ten minutes? Aging is common, and no software mends it.
2. Unlock it and start its recovery system.
3. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
4. Igor has no layout for a round screen. As a voice device with a clock it could do without one at first.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
