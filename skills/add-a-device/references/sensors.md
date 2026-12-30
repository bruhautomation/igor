# Sensors, lights and the mute button

## Which sensors are there

The survey lists what the kernel found. **Nothing listed does not mean nothing there:** the maker's own kernel or
device tree may name a chip that ours has no driver for. Until a part is measured, write its `driver` and `name`
and leave the rest `unknown`; the program then leaves it alone.

## Motion and light

`driver: iio`, with part of the name from `cat /sys/bus/iio/devices/*/name`.

- **Motion:** `right` and `up` say which of the sensor's directions point right and up on the upright panel.
  Lay it flat, stand it on each side, and read `in_accel_{x,y,z}_raw`: the direction that shows about +1 g
  points up. The picture then turns as the device is turned. Ask the person to try all four sides.
- **Light:** cover it and shine a lamp at it. `lux` in `/bench/health` must follow.
- A driver that gives the lux in a file of its own, outside `/sys/bus/iio`: `driver: file` and its `path`.
- A sensor that answers once and then never again often has a driver that gave up at the start. Letting go of it
  and taking it again (`unbind`, `bind`) helps.

## Vibration

`driver: input` and part of its name. Try 20, 40, 60 and 80 ms while the person holds the device: `least_ms` is
the shortest that is felt.

## Lights

- `driver: strip`: one file that takes every light's color in one write, as hexadecimal digits. `count`,
  `front` (the number of the light at the front), `counterclockwise`, `order` (rgb, grb and so on), and
  `first_write` for files that stop the kernel's own show.
- `driver: leds`: one light from `/sys/class/leds`.

Light them one after another and have the person say where each is. Then: listening gathers at the front, the
volume runs clockwise.

## A mute button that is wired to the microphones

`driver: files`. `path` holds 1 while they are cut off. `cut` and `listen` are what a program writes to do it.
**On many devices only the button can give them back.** Then leave `listen` out: OpenIgor shows the truth.

**Never read every file under `/sys`.** Some restart the device when they are read. List them in `never_read`.
