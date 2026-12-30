# Sourced by a device's build: the memory system, and the two images its bootloader and first program want.
# initrd <root folder it starts from> <out>       bootimage <kernel> <dtb> <initrd> <extlinux.conf> <out>
initrd() {
  local R=$WORK/root; sudo rm -rf "$R"; sudo cp -a "$1" "$R"
  sudo rm -f "$R/init" "$R/etc/mdev.conf"; sudo mkdir -p "$R/etc/igor"
  sudo install -m 755 base/init "$R/init"; sudo install -m 644 devices/$D/device.env devices/$D/hooks "$R/etc/igor/"
  sudo install -m 755 chips/$CHIP/battery chips/$CHIP/bootset base/pick "$R/usr/bin/"
  sudo find "$R" -exec touch -h -d "@$SOURCE_DATE_EPOCH" {} +
  (cd "$R" && sudo find . | LC_ALL=C sort | sudo cpio -o -H newc -R 0:0 --reproducible 2>/dev/null) | xz -T0 -6 --check=crc32 > "$2"
}
bootimage() {
  local B=$WORK/boot; rm -rf "$B"; mkdir -p "$B/extlinux"
  cp "$1" "$B/vmlinuz"; cp "$2" "$B/device.dtb"; cp "$3" "$B/initrd"; cp "$4" "$B/extlinux/extlinux.conf"
  rm -f "$5"; mke2fs -q -t ext2 -b 1024 -I 256 -L igor-boot -O ^64bit,^extent,^metadata_csum,^has_journal,^flex_bg,^huge_file,^dir_nlink,^extra_isize -E root_owner=0:0 -d "$B" "$5" 65536
}
systemimage() { rm -f "$1"; mke2fs -q -t ext2 -b 1024 -I 256 -m 0 -L "$SYSTEM_LABEL" -O ^64bit,^metadata_csum,^has_journal -E root_owner=0:0 -d "$S" "$1" "${2:-131072}"; }
