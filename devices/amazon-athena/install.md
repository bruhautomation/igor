# Taking the lock off an Echo Show 8, 2nd generation

This comes once, before Igor, on a Show that still runs Amazon's software. It takes about half an hour. No soldering, no
opening.

**It erases the Show, ends any warranty, and can break it for good if the power goes at the wrong moment.** Never write
`tee1`, `lk` or the preloader: nothing brings it back after that.

Is it the right one? The 8 inch Show from 2021, model **A8H3N2** on the bottom. The one from 2019, C7H6N3, is another device inside.

## With an AI agent

Plug the Show in, open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.

It does what follows with you.

## By yourself

You need a micro-USB cable that carries data, the Show's own power supply, [Python 3](https://www.python.org/downloads/), and from
[the unlock's thread at XDA](https://xdaforums.com/t/4804958/), with a free account, the newest **saiyaku-athena ZIP** by R0rt1z2, who made
this unlock.

1. **Unpack it.** On Windows, install the driver in `bin/drivers` first.
2. **Unlock.** Take the power from the Show. In the ZIP's folder run `meta-step.bat`, or `./meta-step.sh` on Linux and Mac, and type
   `YES`. Now connect the USB cable to the computer, then the power. It often takes several tries: take off both, run it again.
   It ends in the recovery system, **TWRP**, on the Show's screen.
3. **Leave the software that is on it.** Igor takes the tuning of the loudspeaker's amplifier from there, which protects the
   speaker and differs between Shows. Do not format or flash anything in TWRP yet.

Then go to Igor's folder, with the Show still plugged in:

```
git clone https://github.com/bruhautomation/igor
cd igor
python install.py
```

(`python3` on Mac and Linux.) If it says that the storage cannot be read, choose **Wipe, Format Data** in TWRP and run it again.

*What was tested:* Igor was put on one Show, over Wi-Fi, from another Linux that ran on it. Not tested yet: beginning from TWRP.

## When something is odd

| What you see | What to do |
|---|---|
| The unlock waits and nothing happens | Both cables off, start it again, USB first and then power |
| It started Amazon's software | Hold **volume up** while you connect the power: TWRP |
| Nothing at all | Hold **volume down** while you connect the power: fastboot. `unbrick-step` from the ZIP brings back its start-up parts |

What was in the start-up partitions before Igor is in `backups/`, where the installer put it.
