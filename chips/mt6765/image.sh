# Sourced by the build files of the devices with this chip. The kernel, the radio's drivers and its
# software are the maker's and come from each unit itself, so there is nothing in it that could not be given away.
. base/image.sh
startup "$OUT/initrd" packed=gzip      # this kernel cannot unpack xz
systemimage "$OUT/system.img"
payload "$OUT/igor-$D.tar.gz" "$OUT/initrd" "$OUT/system.img"
PARCEL=("system.img=$OUT/system.img" "initrd=$OUT/initrd")   # see base/install
