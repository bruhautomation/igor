# Notes: Fire HD 10 (2021)

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Its chip is the MT8183, the same as the Echo Show 8 of 2021 (`amazon-athena`),
**for which Igor already ships its own Linux 6.18 with working ALSA sound**. That kernel is the head start: it is the one device of all that already solves the sound question on this chip. A 1080p 10 inch
screen and two microphones make it the best voice panel of the Fire tablets. Next: an unlockable unit, then the unlock.

Every fact here is *reported*. Amazon's name for it is `trona`, and the Plus is `KFTRPWI`.

## Look first, change nothing

1. The label: **KFTRWI** (3 GB) or **KFTRPWI** (the Plus, 4 GB). The HD 10 of 2019 is `maverick`, also MT8183, with its own way in.
2. **Keep it off the Wi-Fi.** The unlock is fresh and Amazon is expected to patch it: a unit that updates may lose the way in. Grab and unlock units now, others say.
3. Read the Fire OS version. A temporary root is reported up to 7.3.2.1, and 7.3.3.1 is said to patch it; check the current thread.

## Getting in

The 2026 way, through [the trona thread](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-fire-fire-hd-10-fire-hd-10-plus-11th-gen-trona.4805805/): first a temporary root (GhostLock), then `amonet-trona` run from that root writes a patched bootloader. It starts a recovery system (TWRP).

- **It works only on some units.** It depends on a setting burnt into the chip at the factory. On a unit set the other way the same write **bricks it for good**, with no recovery, which is why its own guide says never to touch the bootloader by hand. Treat every unit as if it might be the unsafe one until the tool itself says otherwise.
- **Never take an over-the-air update** before unlocking, and once in never write the bootloader by hand.
- Copy every partition before Igor is built.

**A way back:** the thread has Amazon's software and an unbrick path, which itself relies on the same factory setting.

## What to expect of the hardware

- **Chip MT8183, like `amazon-athena`.** Igor's 6.18 kernel for athena is the starting point, and the reason sound can work here where it is unsolved on the MT8163 Fires. The traps in `chips/mt8183/notes.md` hold.
- **Screen:** 1920 by 1200, 10 inch, the best of the Fire tablets. **Two microphones.** 3 GB of memory, 4 in the Plus.
- A LineageOS 18.1 (Android 11) runs on it, with Wi-Fi, Bluetooth, the sensors, the cameras, sound and the battery all reported working, which shows the hardware is well understood.

## Nobody knows yet

- Whether a given unit has the factory setting that lets it unlock, or the one that bricks. There is no safe way to tell in advance that anybody has published.
- How much of Igor's athena kernel fits trona unchanged: same chip, different board.
- How well the two microphones hear across a room with Igor's own sound cancelling.

## Sources

- [The trona unlock thread](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-fire-fire-hd-10-fire-hd-10-plus-11th-gen-trona.4805805/), 2026-10-21, and a [field report](https://github.com/amazon-oss/releases/issues/35) of LineageOS 18.1 on one. Both read 2026-12-31.
- A [study of what the unlock actually writes](https://github.com/wjdob/firehd11g-unlock-public/blob/main/exploits/AMONET-TRONA-DELTA.md), read 2026-12-31: the factory-setting condition that decides unlock-or-brick.
- The chip and the sound: Igor's own athena work, and others' findings, see [NOTICE](../../NOTICE).
