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
| `echo` | Amazon's Echos | The maker's or a community kernel, our program on top |
| `pc` | Old laptops and all-in-ones | Any small Linux, from a USB stick first |
| `android` | Devices with no way in | An app. It does not exist yet, so say so |

Choose the first that has a good answer to all three: is there a kernel that knows this chip, is there a
published way to start our software, and is there a way back?

## Where to look, in this order

1. `devices/` and `chips/` here.
2. Published work for the exact model: postmarketOS's wiki, lk2nd's device list, LineageOS, XDA, the known
   tools for that chip.
3. The same for a near relative with the same chip, as a clue and never as a recipe.

## The first start

Prefer whatever leaves storage alone: `fastboot boot`, a USB stick, or a folder in memory. If something already
runs Linux on it with a root console, OpenIgor itself can be tried without installing anything:

```
mkdir -p /run/try/igor            # memory: a restart forgets it
# copy there: igord, models/, start, keep, device/device.yaml (and device/setup if there is one)
sh /run/try/igor/start /run/try/igor
```

Stop whatever else holds the screen and the sound first, and know how to start it again.

## The plan the owner agrees to

Four sentences: what is erased, what can go wrong, whether there is a way back and whether anybody has tried
it, and how long it takes them. If nothing can be read before the unlock, say that there will be no backup.
