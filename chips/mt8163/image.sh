# Sourced by the build files of the devices with this chip. The kernel and the radio's software are the maker's and
# come from each unit itself, so there is nothing in it that could not be given away.
. base/image.sh
startup "$OUT/initrd"
systemimage "$OUT/system.img"
payload "$OUT/igor-$D.tar.gz" "$OUT/initrd" "$OUT/system.img"
PARCEL=("system.img=$OUT/system.img" "initrd=$OUT/initrd")   # see base/install
