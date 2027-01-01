# Igor: device folder format

One device is one folder. Everything the project knows about that device is in it.

## 1. What's in the folder

```
devices/<maker>-<model>/
  device.yaml   the facts: what it is, what it has, how to drive it
  README.md     the page people read: what works, problems, how to install
  notes.md      what was learned, including what did not work
  setup         optional: a short script that runs before the program, for what no driver covers
  build         how its install files are made from shared parts; needs the next two
  device.env    the names of its partitions, and the battery's limits
  hooks         what must run early (before the drivers) and late (once storage is there)
  firmware.yaml only for the route esphome: how its parts are wired
  tests/        results, one file per test run

chips/<chip>/
  chip.yaml     which kernel, bootloader and tools this family uses
  notes.md      what holds for every device with this chip
```

**Chip folders are what make the project get easier over time.** If a fact is true for every device with that
chip, it goes there and not in the device's folder.

## 2. Rules

1. **Facts, not guesses.** Anything nobody checked is `unknown`.
2. **Say how it is known.** `measured` on a real unit, `listed` by its kernel and not tried, `vendor` from the maker, `reported` by others, `unknown`.
3. **No instructions in `device.yaml`.** It holds values. If a device needs steps, they go in `setup`.
4. **Nothing private.** No serial numbers, network names, addresses, passwords or calibration files.
5. **No maker's software.** Say where the owner gets it, or how to take it from their own unit.
6. **One exact model per folder.** Models that look alike often aren't the same.

`go run ./cmd/igorcheck devices/*` tests all of this that a program can test. It says where something private
is, never what.

## 3. The fields

| Field | What it says |
|---|---|
| `format`, `id`, `name`, `maker`, `chip`, `cpu` | `format` is 1. `id` is the folder's name. `cpu` is `arm64`, `arm` or `amd64`, or the chip itself for a microcontroller |
| `route` | `linux`, `echo`, `pc`, `android`, or `esphome` for a microcontroller |
| `status` | `described`: only facts so far, nobody has run Igor on one. Then `experimental`, `supported`, `unmaintained` |
| `known_as` | How the installer recognizes it: `file` and `is`, or `model`, the word its maker's Android gives itself in `vendor`'s `build.prop` |
| `badges` | Earned by tests on this system only |
| `never_read` | Files that harm the device when they are read |
| `not_the_same_as` | Models that look alike and are not |
| `seen_as` | What such a device calls itself, for `whatis.py`: `model`, `product` and `label`, each a list on one line. `label` is what is printed on it |
| `memory_mb`, `storage_gb` | As sold |
| `needs_soldering`, `erases_everything` | `true`, `false` or `unknown` |
| `way_back` | `possible`, `how`, `tested`, each `unknown` until it is known |
| `wifi` | `prefer`: with `2.4GHz`, that band is tried first and the other only when there is nothing else. For people: `known_by`, `calibration` (`per-unit`), `power_saving` |
| `storage_care` | `high` for worn or raw flash |

Any part may be `none` or `unknown` instead of a description.

| Part | `driver` | Its values |
|---|---|---|
| `screen` | `drm`, `fb` | `fb` is the older way, `/dev/fb0`. `size` of the panel itself, `diagonal_in`, `stands`: `landscape` and so on, for a panel that is mounted turned |
| `backlight` | `sysfs` | `curve`. It is found in `/sys/class/backlight`, or as `lcd-backlight` among the lights |
| `touch` | `input` | `name`, `or_named` for models that come with one panel or another, `swap`, `flip` (x, y, xy), `max`. Left out means not turned |
| `speaker` | `alsa` | `path`, the form of the samples, `queue_ms`, `never_stops`, `volume`, `before_opening`, `once_playing`, `jack` |
| `microphone` | `alsa` | `path`, the form, `use`, `count`, `gain`, `settle_ms`, `card`, `before_opening` |
| `sensors.motion` | `iio` | `name`, `right`, `up`: which of the sensor's directions those are (`x`, `-y` and so on), or `unknown`: then it is left alone |
| `sensors.motion` | `file` | `path` of a file with x, y and z in hexadecimal, `one_g`: its number for 1 g, `right`, `up` |
| `sensors.near` | `file` | `path` of a file with a number that grows as something comes closer. Those the kernel lists with the others need no entry |
| `sensors.light` | `iio` | `name`. It may measure lux, or count red, green and blue |
| `sensors.light` | `file` | `path` of a file with the lux. `sensors.or_light` lists other files, for models that come with one sensor or another |
| `buttons` | | `names` of the input devices, `keys`: the kernel's numbers and our names |
| `mute` | `files` | `path` of the state, `cut` and `listen`: what a program writes. Leave out what only the button can do |
| `mute` | `switch` | `name` of the input device that shows the button as a switch. Only the button moves it |
| `lights` | `strip` | `path`, `count`, `front`, `counterclockwise`, `order`, `first_write` |
| `lights` | `leds` | `name` in `/sys/class/leds` |
| `vibration` | `input` | `name`, `least_ms`: how long until anything is felt |
| `battery` | `sysfs`, `report` | `present`, `volts` empty and full, `path` |
| `bluetooth` | `file`, `kernel` | `path`, `address` |
| `camera` | `raw` | `sensor` and `behind_it`: how the V4L2 names of the sensor and of what receives it begin and end. `size`, `first_colors` (`bggr`, `rggb`), `longest_exposure` in lines, `gain_of_one`, `most_gain`, `black` |
| `camera` | `mediatek` | For MediaTek's kernels with `/dev/kd_camera_hw`: `place` the kernel has the sensor at, `connector` of the chip, `lanes`, and `size`, `first_colors` (also `gbrg`, `grbg`), `longest_exposure`, `gain_of_one`, `most_gain`, `black` as above. `test_pattern: true` shows the sensor's own bars instead of the room. `lens`: `path`, `motor` as the kernel's driver is called, and the positions `far` and `near` between which it looks for the focus |
| `camera_behind` | the same | A second camera, on the back. A setting chooses which of the two sees. With `upright` (`portrait`, `landscape`, `portrait-flipped` or `landscape-flipped`), for any camera, its pictures turn with the device: it is how the screen stands when they are upright by themselves |

**The form of the samples:** `format` (`s16`, `s24-packed`, `s32`, `s32-low`), `rate`, `channels`,
`buffer_frames` (least and most), `period_frames`, `swap`. What is left out is 16 bits, 48000 with two channels
for the speaker, 16000 with one for the microphone.

**`use`** lists the channels that are microphones. Name all of them, and no copy of the speaker: from two on they work
together, see [MICROPHONES.md](MICROPHONES.md). Their order and where they sit do not matter.

**`never_stops`** keeps a speaker running on silence while nothing plays. Some amplifiers are set up anew each time
sound begins, and the start of a beep is lost. Only for devices that stay plugged in.

**`before_opening` and `once_playing`** set a sound chip's controls in order. Each has a `name` and a `value`: a
number, a word from the control's own list, or bytes. `from` instead of `value` names a file with the bytes, for
what may not be published or differs from unit to unit; `setup` writes it. `wait_ms` waits first, `twice` writes the
other value first, `if_there_is` says that not every kernel has it.

**`jack`** is for a headphone jack that the sound chip has to be told about: `state` is a file that is 0 while nothing is
plugged in, `plugged` and `unplugged` are controls in the same form.

**`bluetooth`** says where the radio is. Igor brings its own Bluetooth and needs only the line to the radio. `file`: the maker's
driver offers it as a file, `path`. `kernel`: the kernel has Bluetooth, and `base/start` borrows the radio from it. `address` is a
file with the unit's own address, for radios that all wake with the same one.

**A microcontroller** (`route: esphome`) has no kernel that hands its parts over. Its `speaker`, `microphone`, `lights`
and `mute` have the driver `firmware`, which says only that they are there. How they are wired is in
`firmware.yaml`, an ESPHome file beside this one, and what they do is Igor's own component in `base/esp`. The settings,
wake words and page come from the same lists as on every other device: `cmd/igoresp` writes them into the build.

Every button can be given a job in the settings, for a press, a double press and a hold. A device's file only
names them.

## 4. The Vizio XR6M10 as an example

```yaml
# Vizio's 6-inch SmartCast tablet remote. Everything here was measured on real units unless it says otherwise.
format: 1
id: vizio-xr6m10
name: XR6M10 tablet remote
short: Vizio tablet              # what people call it: its first name is this and the end of its address
maker: Vizio
not_the_same_as: [XR6P10]        # looks alike, different firmware
chip: msm8916                    # an APQ8016, the version without a phone modem
cpu: arm64
memory_mb: 2048
storage_gb: 8

route: linux
status: experimental
needs_soldering: false
erases_everything: true
way_back:
  possible: true
  how: write Vizio's own software package in Qualcomm emergency mode
  tested: unknown

screen:
  known_by: measured
  size: [720, 1280]
  driver: drm
  diagonal_in: 6
backlight: { driver: sysfs, curve: 1.6 }
touch:
  known_by: measured
  driver: input
  name: ft5x06

speaker:
  known_by: measured
  driver: alsa
  path: /dev/snd/pcmC0D0p
  queue_ms: 80
  volume:
    card: /dev/snd/controlC0
    controls: [RX1 Digital Volume, RX2 Digital Volume]
    full: 84                     # 0 dB; one step is one decibel
    range_db: 40
  before_opening:                # headphone outputs into the speaker amplifier
    - { name: RX1 MIX1 INP1, value: RX1 }
    - { name: RX2 MIX1 INP1, value: RX2 }
    - { name: RDAC2 MUX, value: RX2 }
    - { name: HPHL, value: Switch }
    - { name: HPHR, value: Switch }
    - { name: Speaker Switch, value: 1 }
microphone:
  known_by: measured
  driver: alsa
  path: /dev/snd/pcmC0D1c
  count: 1
  card: /dev/snd/controlC0
  before_opening:                # the maker's own gain: more, and it distorts on the tablet's own speaker
    - { name: DEC1 MUX, value: ADC1 }
    - { name: ADC1 Volume, value: 6 }
    - { name: TX1 Digital Volume, value: 84 }
  settle_ms: 300                 # the chip thumps as it powers up
  gain: 4                        # the chip's own gain is kept low, or it distorts on its own speaker

sensors:
  motion: { driver: iio, name: mpu, right: -x, up: y }
  light: { driver: iio, name: apds9930 }

buttons:
  known_by: measured
  names: [pwrkey, gpio, resin]
  keys: { 116: power, 115: volume-up, 114: volume-down }
vibration: { driver: input, name: vib, least_ms: 42 }   # under 40 ms nothing is felt
lights: none
camera: unknown

wifi:
  known_by: measured
  calibration: per-unit          # taken from the owner's own tablet during backup
  power_saving: false            # turned off on both units
  prefer: 2.4GHz                 # 5 GHz passes nothing for a while after joining

battery:
  present: true
  driver: report                 # the kernel only knows the charger; the base measures the rest
  path: /run/battery.report
  volts: [3.4, 4.05]             # empty and full, for a rough percentage
  charge_between_c: [10, 45]
  charge_current_ma: 720         # the maker allows 1440
  switch_off_below_mv: 3400
  switch_off_tested: false

storage_care: high               # one unit is past its rated life
badges: []
```

## 5. Test results

Each run is one small file: date, version, what was tested, the numbers, and who confirmed what they saw or
heard. A failed test stays on record. A badge points to the newest passing result, and is lost when a newer
version fails.

| Badge | Needs |
|---|---|
| Screen | Right colors and way up, no tearing seen by a person, dims and turns off |
| Touch | Taps land within a few millimeters at all four corners |
| Speaker | Clear at low and high volume, judged by a person; no drop-outs in 10 minutes |
| Voice | Wake word and answer work from 3 meters, in quiet and with its own music playing |
| Sensors | Every listed sensor changes when the real thing changes |
| Camera | Picture is right way up, and the off switch really stops it |
| Battery-safe | Charges after a normal start, and stops when too hot, too cold or full |
| Updates | A good update installs, and a broken one goes back by itself |

The figures are starting values. They get adjusted with the first real devices.
