# Judging a published unlock

A method is good enough when **all** of these hold:

- It names the exact model. Two models that look alike often need different files: compare the model number on
  the label, the build number and the chip.
- It fits the version that is installed now. If the device would update itself first, keep it off the network.
- It comes from its first author, not from a stranger's copy.
- Others say that it worked for them.
- You have read its scripts and can say what each step writes, and where.

## Before starting

- Write down the way out of each mode it uses.
- Write down what each step normally prints, alarming lines included. Some unlocks print an error as a normal
  part of working.
- Find out how many tries are normal. One exploit takes four on a good day. That is not "failed twice".
- Charge the battery to at least half.
- Take away every other device of the kind, or name the serial number in every command.

## Traps that have caught people

- **A maker's own fastboot may be a dead end.** On one tablet almost every command had been removed, restart
  included, and only 15 seconds on the power button led out.
- **Going back to an older system can destroy a device** when the unlock has moved a version counter.
- On Windows a device in its emergency mode may need another driver before any tool sees it.
- If soldering is needed: five volts are never connected to the pads. Check for shorts between the data lines,
  ground and the supply with a meter, and look at it magnified, before the first power. An Echo Dot died here.
