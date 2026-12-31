# Rockchip PX30

**Nobody has run Igor on this chip.** All of this is *reported*, from the Sonoff NSPanel Pro.

- The current Linux knows the chip, its graphics (`panfrost`) and its sound. What is missing for a device is its board file.
- `2207:330d` is a mode of the bootloader on the storage, not of the chip: with the bootloader gone, it is gone too. The chip has an emergency mode of its own below that. Nobody describes how to reach it on these panels.
- The bootloader finds its partitions **by name**, and stops looking at the first empty entry of the table. It reads the table again from its copy at the end when the first is damaged.
- `misc` tells it to start from `recovery`, as on Android.
- Many wall panels of small brands have this chip on the same board. Their bootloaders and software differ, and some refuse to be read.
