# Touch and buttons

## Touch

`name` is part of what the kernel calls it: `cat /sys/class/input/event*/device/name`. The program wants the
panel's own directions. Have the person touch the four corners, in this order: top left, top right, bottom
right, bottom left.

- Across and down are exchanged: `swap: true`.
- Mirrored: `flip: x`, `y` or `xy`.
- It stops short of the edge: `max: [x, y]`, the largest values it gives.

## Buttons

`names` are the input devices that carry them, `keys` are the kernel's numbers with our names. Press each once
and watch, with `evtest` or by reading `/dev/input/event*`.

The usual names are `power`, `volume-up`, `volume-down`, `mute` and `action`. Any other name is fine: every
button can be given a job for a press, a double press and a hold in the settings, and tells Home Assistant
about each. There is nothing to program.

**Watch for buttons nobody pressed.** Headphone sockets and touch chips announce keys they do not have, at
every start. Name the real devices, not "everything".
