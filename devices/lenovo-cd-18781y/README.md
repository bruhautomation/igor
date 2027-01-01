# Lenovo ThinkSmart View

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is new to Igor, but a current Linux exists that has a board file for this very device, and people run Linux on it.

**What it can cost:** everything on it is erased, and it no longer works with Microsoft Teams. Lenovo's software can be written back over USB, others report. It is not opened: the USB port is under a rubber foot.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have a Lenovo ThinkSmart View here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the model on the label: **CD-18781Y**.
2. Start the emergency mode and copy the whole storage. Nothing is written before that.
3. Build lk2nd and a kernel from the sources in `chips/msm8953/notes.md`, and start them.
4. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
5. Start Igor from memory, and go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
