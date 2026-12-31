# Sourced by the build files of the devices with this chip. The kernel is our own (devices/*/kernel); the Wi-Fi's
# software is MediaTek's, which may be passed on.
. base/image.sh
[ -f "$PARTS/kernel" ] || { echo "there is no $PARTS/kernel: devices/$D/kernel/build <work folder> $PARTS"; exit 1; }
startup "$OUT/initrd" lib/firmware/mediatek/mt7663pr2h.bin="$PARTS/firmware/mt7663pr2h.bin" lib/firmware/mediatek/mt7663_n9_v3.bin="$PARTS/firmware/mt7663_n9_v3.bin" \
  lib/firmware/mediatek/mt7663pr2h_rebb.bin="$PARTS/firmware/mt7663pr2h_rebb.bin" lib/firmware/mediatek/mt7663_n9_rebb.bin="$PARTS/firmware/mt7663_n9_rebb.bin"
cp "$PARTS/kernel" "$OUT/kernel"; systemimage "$OUT/system.img"
payload "$OUT/igor-$D.tar.gz" "$OUT/initrd" "$OUT/system.img"
PARCEL=("system.img=$OUT/system.img" "initrd=$OUT/initrd" "kernel=$OUT/kernel")   # see base/install
