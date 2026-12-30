# Amazon Echo Dot, 3rd generation, 2019 board

**Nobody has started OpenIgor on this device yet, and there is no installer for it.** This folder holds what the
TECHO5 project found out about its hardware (MIT License, [github.com/HuskerMinion/techo5](https://github.com/HuskerMinion/techo5)),
in the form OpenIgor's drivers read. The drivers are built and tested on a PC only.

The bottom has to be opened, and three pads inside connected by soldering or with spring pins. **Never connect five volts.** A bad write to the start-up parts cannot be mended.

## What is next

1. Take a unit that already runs Linux with a root console, and stop what runs on it.
2. Try OpenIgor from memory, as [the skill](../../skills/add-a-device/references/routes.md) describes. A restart
   brings back what was there.
3. Go through the hardware in the skill's order, beginning quietly with the speaker.

What the chip needs is in its [notes](../../chips).
