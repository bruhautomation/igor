# Battery and charging

A device on a wall is on its charger for years. That is the hardest thing for a battery, so this part is not
optional.

1. **Look at it.** Swollen, hot or leaking: stop.
2. Find the battery's data in the maker's device tree: the highest voltage, the current, the temperatures.
   Never go above any of them, and prefer less.
3. Charge only between 10 and 45 °C. If the kernel does not see to that, something else must, as
   `chips/msm8916/battery` does.
4. **Test after a normal start from storage,** not after one from the PC.
5. Prove that it gains. The voltage while charging proves nothing. Measure it off the charger, with the same
   things running, before and after 15 minutes. The current must cover the running device as well.
6. See it stop: when full, when too warm, when too cold.

A helper such as `battery watch` is started by the `late` part of the device's `hooks`. When OpenIgor runs from
memory on a system that is not ours, nobody starts it: start it by hand, or the program knows no battery.

If the kernel has a battery driver, `driver: sysfs`. If only something of ours knows, `driver: report` and the
file it writes. `volts` are empty and full, for a rough percentage; leave it out until both are known.
