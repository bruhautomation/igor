#!/bin/sh
# Says what a device is and has. It only reads, and it changes nothing.
#   Android:  adb -s <serial> shell < survey.sh          Linux:  sh survey.sh
# It does not walk through all of /sys: some files there restart a device when they are read. It leaves out
# serial numbers, hardware addresses and network names, so what it prints can be shared.
s() { echo; echo "== $1"; }
r() { [ -r "$1" ] && echo "$1: $(head -c 300 "$1" 2>/dev/null | tr '\0\n' '  ')"; }
g() { command -v getprop > /dev/null 2>&1 && for p in "$@"; do v=$(getprop "$p"); [ -n "$v" ] && echo "$p: $v"; done; }

s "What it is"
g ro.product.manufacturer ro.product.model ro.product.device ro.product.board ro.board.platform ro.build.display.id ro.build.version.release ro.build.version.security_patch ro.product.cpu.abi ro.sf.lcd_density
r /sys/firmware/devicetree/base/model; r /sys/firmware/devicetree/base/compatible
r /proc/idme/device_type_id; r /sys/class/dmi/id/sys_vendor; r /sys/class/dmi/id/product_name
uname -srm
s "Is it locked"
g ro.boot.flash.locked ro.boot.verifiedbootstate ro.oem_unlock_supported sys.oem_unlock_allowed ro.boot.veritymode ro.secure ro.debuggable
echo "this shell is user $(id -u 2>/dev/null)"
s "Processor and memory"
grep -E "Hardware|model name|CPU part" /proc/cpuinfo | sort | uniq -c
r /sys/devices/system/cpu/present; r /sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq
grep -E "MemTotal|MemAvailable" /proc/meminfo
s "Storage"
for d in /sys/block/mmcblk[0-9] /sys/block/sd[a-z] /sys/block/nvme*; do [ -e "$d" ] || continue
  echo "${d##*/}: $(( $(cat "$d/size") / 2097152 )) GB"; r "$d/device/life_time"; r "$d/device/pre_eol_info"; done
[ -r /proc/mtd ] && cat /proc/mtd
for u in /sys/class/block/*/uevent; do n=$(sed -n 's/^PARTNAME=//p' "$u" 2>/dev/null); [ -n "$n" ] && { d=${u%/uevent}; echo "${d##*/} $n $(( $(cat "$d/size") / 2 )) KB"; }; done
s "Screen"
for c in /sys/class/drm/card*-*; do [ -e "$c" ] && { r "$c/status"; r "$c/modes"; }; done
r /sys/class/graphics/fb0/virtual_size; r /sys/class/graphics/fb0/modes
for b in /sys/class/backlight/*; do [ -e "$b" ] && r "$b/max_brightness"; done
command -v wm > /dev/null 2>&1 && wm size
s "Touch and buttons"
for i in /sys/class/input/event*/device; do r "$i/name"; k=$(cat "$i/capabilities/key" 2>/dev/null); [ "${k:-0}" != 0 ] && echo "   its keys, as bits: $k"; done
s "Sound"
r /proc/asound/cards; [ -r /proc/asound/pcm ] && cat /proc/asound/pcm
command -v amixer > /dev/null 2>&1 && amixer -c0 controls 2>/dev/null | sed 's/.*iface=\([A-Z]*\),name=/\1 /' | sort -u
s "Camera"
for c in /sys/class/video4linux/*/name; do [ -e "$c" ] && r "$c"; done
s "Sensors"
for i in /sys/bus/iio/devices/*/name; do [ -e "$i" ] && r "$i"; done
s "Lights"
ls /sys/class/leds 2>/dev/null
s "Battery and power"
for p in /sys/class/power_supply/*; do [ -e "$p" ] || continue; echo "${p##*/}"
  for f in type present status health capacity voltage_now voltage_max_design temp technology cycle_count charge_behaviour constant_charge_current_max; do r "$p/$f"; done; done
s "Radio"
for n in /sys/class/net/*; do [ -e "$n/wireless" ] || [ -e "$n/phy80211" ] || continue; echo "${n##*/}: $(readlink "$n/device/driver" 2>/dev/null)"; done
s "How long it has been on"
cut -d. -f1 /proc/uptime | sed 's/$/ seconds/'
