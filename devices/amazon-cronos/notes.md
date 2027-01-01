# Notes: Echo Show 5, 2nd generation

## Where it stands

2026-12-31: prepared from what others published. **Nobody has held one with Igor in mind.** Next: the checks below, then the unlock.

Every fact here is *reported*, unless it says otherwise. Amazon's name for it is `cronos`.

## Look first, change nothing

1. The label on the bottom: **C76N8S**.
2. Keep it off the Wi-Fi. Amazon may update it to a version that cannot be unlocked, and it never goes back to an older one.
3. Fastboot, a mode in which it only answers questions: unplug it, hold **volume down, volume up and the microphone button** together, plug the
   power in, and keep holding until the screen says fastboot. Then the USB cable, one that carries data. To leave: `fastboot reboot`.
4. `python skills/add-a-device/scripts/whatis.py`, or by hand:

   ```
   fastboot getvar product
   fastboot getvar lk_build_desc
   ```

   `product` has to be `AEOCN`. Anything else is another model: stop.
5. `lk_build_desc` begins with the bootloader's version and its date. `44072a3-20240709`, in Fire OS builds 6208 to 8892: the unlock takes it. A date of **2026** comes with build 8848, and the unlock refuses it

## Getting in

[firebreak](https://github.com/bboe/firebreak) runs [the unlock by R0rt1z2](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-echo-show-5-2nd-gen-2021-cronos.4772596/) for this model and needs no account:

```
uvx firebreak@latest unlock
```

On Windows: `uvx --managed-python firebreak@latest unlock`, in PowerShell as administrator, after its own preparations. It asks before it erases. It was run on this model from a Mac.

- It rewrites the bootloader and erases everything. Never unplug the Show while it runs.
- **Only files for this model.** Those for the other Shows have the same names inside, and leave it restarting for ever.
- `firebreak twrp` starts the recovery system, `firebreak backup <folder>` copies every partition. That folder is private: it holds this unit's own numbers.
- Its recovery system is started from the partition `swdl`, not from `recovery`, and is 32-bit.
- Afterwards never write `lk`: that locks it again. **There is no known way in below the bootloader** on this model.

**The way back:** `firebreak stock` puts Fire OS 6 on it again. Others did that on a real one.

## What to expect of the hardware

- **Speaker:** a MAX98396, in some units a TAS5805M. **Never touch `Ext_Speaker_Amp_Switch`:** here it resets the amplifier, and there is no sound until
  the next start. It begins in a safe mode that is 30 dB too quiet, which has to be cleared.
- **Microphones:** `pcmC0D22c`, 16 kHz. Channels 0 and 1 are microphones, 2 and 3 what the speaker plays. That copy is no good for cancelling
  the echo: it folds back what is above 8 kHz. Use what Igor itself plays.
- **Mute:** a chip switches the microphones off. Software can do that too, but only the button switches them on again.
- **Playback:** with nothing else open, a buffer of more than 12 KB on `pcmC0D0p` crashes the 4.9 kernel. Others keep `pcmC0D1c` open meanwhile.
- **No headphone jack.**
- **Wi-Fi and Bluetooth** are an MT7668. Its Wi-Fi module can be loaded again, its Bluetooth one must not. wpa_supplicant 2.9 works, 2.11 is
  refused by the access point ("wrong key").
- **The screen** comes from one of several makers, and the bootloader tells the kernel which. A kernel of our own has to know all of them.

## Nobody knows yet

- How much memory and storage it has. `survey.sh` says.
- **Which kernel Igor would start.** The Echo Dot 2 uses the unit's own from Amazon. LineageOS has a 4.9 with source for this Show, and that is what others
  used for a Linux of their own on it. Nobody has tried either with Igor.
- Whether the screen comes as `drm` or as `fb`, which way up, and what the kernel calls the touch panel. Which chip the touch panel has is not known either.
- Where the settings can live, how large the start-up partition is, and from which partition a start-up system of our own starts.
- Whether the rest of Igor for the Echo Dot 2's chip (`chips/mt8163/`) fits: it was made for Amazon's 3.18 kernel.

## Sources

- [firebreak](https://github.com/bboe/firebreak) and its [notes on this model](https://github.com/bboe/firebreak/blob/main/docs/unlocking.md#echo-show-5-2nd-generation), read 2026-12-31.
- [Kiosk Satellite's images for Echos](https://github.com/jxlarrea/lineageos-echo-kiosk-satellite/tree/main/docs), read 2026-12-31: unlocking step by step, which channel is a microphone, how the mute button behaves. Run on real ones.
- [firebreak's table of devices](https://github.com/bboe/firebreak/blob/main/docs/devices.md), read 2026-12-31: which build ships which bootloader.
- [Android for these Shows](https://github.com/amazon-oss), LineageOS 18.1, unofficial. Its kernel is a 4.9 with source.
- The chips on the board and the traps with the speaker: others' findings, see [NOTICE](../../NOTICE).
- The number it calls itself by: a [public list](https://github.com/alandtse/alexa_media_player/blob/dev/custom_components/alexa_media/const.py) that is right about the four Echos here.
