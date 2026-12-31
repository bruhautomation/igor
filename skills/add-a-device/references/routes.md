# Is it worth it, and which way in

## Health first

Do this before any other work. One tablet was set up for a whole day and then kept switching itself off.

- Does it stay on for an hour, on its charger and off it?
- Is the case swollen, or the screen lifting? Stop.
- How worn is its storage? The survey prints `life_time`: 0x01 is nearly new, 0x0a is the end of its rated
  life, 0x0b is past it. Past it, it can still serve: the system runs from memory and hardly writes. Set
  `storage_care: high`.

## The routes

| Route | For | How it starts |
|---|---|---|
| `linux` | Tablets and displays whose chip has a modern kernel | Our small Linux, running from memory |
| `echo` | Amazon's Echos | The maker's kernel from the unit, or a newer one, and our small Linux from memory |
| `pc` | Old laptops and all-in-ones | Any small Linux, from a USB stick first |
| `esphome` | Voice devices with an ESP32-S3 | Igor is the firmware: [microcontroller.md](microcontroller.md) |
| `android` | **Last resort:** no way in, or no kernel that can be made to work | An app on Android. It is young and little tested, so say so |

Every route above `android` makes OpenIgor the device's own system, and one of those is always tried first. Choose the
one with a good answer to all three: is there a kernel for this chip, is there a published way to start our
software, and is there a way back?

**An old kernel is no reason for the app.** When no modern kernel knows the chip, take the source that the maker
had to publish, with our small Linux on top. Settle the doubtful part first, which is mostly Wi-Fi: without it
nothing else matters. Then the sound. Android's own files on the device show which drivers and firmware they need.
LineageOS is something to compare with and to go back to.

Before anybody takes the `android` route, `notes.md` says what was tried for an own system and what stopped it.

## Where to look, in this order

1. `devices/` and `chips/` here.
2. Published work for the exact model: postmarketOS's wiki, lk2nd's device list, LineageOS, XDA, the known
   tools for that chip.
3. The same for a near relative with the same chip, as a clue and never as a recipe.

## The first start

Prefer whatever leaves storage alone: `fastboot boot`, a USB stick, or a folder in memory. If something already
runs Linux on it with a root console, Igor itself can be tried without installing anything:

On the PC, with Go 1.27 (`GOARCH` is the device's `cpu`):

```
mkdir -p try/igor/device
CGO_ENABLED=0 GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o try/igor/igord ./cmd/igord
cp -r base/start base/keep base/models try/igor/
cp devices/<id>/device.yaml try/igor/device/       # and setup, if there is one
tar czf try.tgz -C try igor
```

Bring `try.tgz` over: `scp` if there is a network, `adb push`, or `python -m http.server` on the PC and `wget` on
the device. Then on the device, as root:

```
mkdir -p /run/try && tar xzf try.tgz -C /run/try   # memory: a restart forgets it
sh /run/try/igor/start /run/try/igor
tail -f /run/igor.log
```

Stop what holds the screen and the sound first, and know how to start it again. `fuser /dev/dri/card* /dev/snd/*`
says what that is; a desktop is usually stopped with `systemctl stop display-manager`, or `rc-service` on Alpine.
Some of Amazon's kernels want the user `igor` in the group `inet` (3003), and port 80 handed on to 8080: `base/firewall`
shows how. When it all works from memory, make it stay: `devices/amazon-biscuit/build` and `chips/mt8163` are the example to follow
for an image, `python3 tools/virtual.py` tries it on a device that is not there, and `install.py` puts it on the real one once
its folder has an `install.md`.

Its settings are in `/run/igor`. Its key for the tests is `/run/igor/web-key`.

## The plan the owner agrees to

Four sentences: what is erased, what can go wrong, whether there is a way back and whether anybody has tried
it, and how long it takes them. If nothing can be read before the unlock, say that there will be no backup.
