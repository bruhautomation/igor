# Console, storage and Wi-Fi

These three come first: everything after them is easier.

## Console

A root shell over the USB cable. With our own small system `base/init` makes one (`OpenIgor` appears as a serial
port on the PC). If nothing appears: is a USB gadget driver there (`ls /sys/class/udc`), and does the kernel notice
the cable at all? Until it works, a message on the screen or a restart after 30 seconds are signs of life too.

## Storage

- Name partitions by their name (`PARTNAME` in `/sys/class/block/*/uevent`), never by number.
- Everything is mounted read-only. Only `/data` is opened for a moment, when a setting is saved.
- Look at the wear (`life_time` in the survey). See `storage_care` in `docs/DEVICE-FORMAT.md`.

## Wi-Fi

1. Does the kernel see the radio? `ls /sys/class/net`, and `dmesg` for firmware it misses.
2. The firmware comes from the unit's own system partition. It is the maker's: say where it is found, never share it.
3. **The calibration belongs to one unit.** Another unit's works badly or not at all, and may break radio rules.
4. The owner types the password, on the device or into a file that you do not print. It goes to
   `/data/wifi/wpa.conf`.
5. Turn power saving off: `iw dev wlan0 set power_save off`.

**Then test it with real amounts, both ways.** 4 MB up and 4 MB down, compared by their sums. Pings are small, and
pass on a radio that loses every long packet. That fault once looked like a bad place for the device and was a
calibration file read four bytes off.

| What is seen | What it often is |
|---|---|
| No `wlan0` | Firmware missing, or it is found under another name |
| It hangs while loading | The wrong type of radio in the device tree |
| Joins, and then nothing for a minute | 5 GHz on some old radios. Try 2.4 |
| Joins, small things work, large ones do not | Calibration |
| It never joins, though the password is right | WPA3 only, or a wpa_supplicant that is too new for the driver |
| Two devices disturb each other | The same hardware address on both |

## Camera

There is a driver for sensors whose raw picture comes through V4L2 on a mainline kernel, see `camera` in
docs/DEVICE-FORMAT.md. For any other, write down whether there is one, and go on.
