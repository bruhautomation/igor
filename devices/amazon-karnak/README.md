# Amazon Fire HD 8 (2018)

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is the one in the Echo Dot 2 and the Echo 2, on which Igor already runs. The unlock is clean and needs no opening.

**What it can cost:** everything on it is erased and it no longer runs Fire OS. Amazon's software can be put back. A write to the wrong place can break it for good.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Amazon Fire HD 8 here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the label: **KFKAWI**, and the Fire OS version. The HD 8 of 2017 (KFDOWI) and 2016 (KFGIWI) are close relatives with their own folders.
2. Keep it off the Wi-Fi so no update raises its version.
3. Unlock it with amonet and start the recovery system, as the notes say.
4. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
5. Start Igor from memory, and go through the hardware in the skill's order. Sound is the open question on every Fire tablet.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
