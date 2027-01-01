# Sonoff NSPanel Pro

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is new to Igor. Another open system, PanelOS, runs on it with a current Linux, so every part is known to work.

**What it can cost:** everything on it is erased. Switching on its developer mode ends Sonoff's own updates for good. It hangs on **mains voltage**: for the first tries it is taken off the wall. If a start fails, it has to be opened to get back.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have a Sonoff NSPanel Pro here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Make sure that it is the square one, 86 by 86 mm.
2. Switch on developer mode and ADB in the eWeLink app. That cannot be undone: decide first.
3. Copy all of its storage over the network, and keep it private.
4. Build a kernel for it from the mainline and a board file of our own.
5. Start Igor from memory, and go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
