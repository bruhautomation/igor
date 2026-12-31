# Saving a device before changing it, and installing

## Save, in this order

1. **What only this unit has.** Wi-Fi calibration, the hardware address, speaker tuning, keys of the maker's.
   No download brings these back.
2. The partition table and every start-up partition.
3. The system partition, if there is room. It also holds the firmware for the radio.

A microcontroller is simpler: `tools/install-esp.py backup` reads all of it, twice, and compares.

Then **check the copies**: read each twice and compare the sums, look at the sizes, and open one. A backup that
was only made is a guess. Keep them outside the repository, in a folder that says which unit they are from.

People's own photos and files are theirs: ask what they want kept, and never look through them.

## Installing

- Get a clear yes to erasing, naming the device.
- Build with `tools/build <device> <out>`. It needs parts that cannot be in this repository; the device's page
  says where they come from.
- Write one thing, then read it back or check its sum.
- Then three cold starts **without help from the PC**. A start from the PC can hide a fault: on one tablet the
  charger worked only after the PC's start, because that had set a bit our own start did not.
- Settings are kept in memory and saved when they change. Wait a minute after pairing with Home Assistant
  before the first restart.

## Way back

Say honestly which it is: tried, or only thought to work. `way_back.tested` in `device.yaml` says so too.
