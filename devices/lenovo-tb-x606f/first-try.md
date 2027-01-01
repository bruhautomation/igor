# Putting Igor on a TB-X606F

**This was done once,** on 31 December 2026. Expect that something does not work, and stop where it does. Each step says what should happen.
It needs a computer with [adb and fastboot](https://developer.android.com/tools/releases/platform-tools), and on Windows WSL.

1. **Look at the battery.** A tablet that turns itself off is no use for this: power that goes while something is written can break it.
   Charge it above 60%.
2. **Android 10?** Settings, About tablet. Update it as far as Lenovo offers, and sign out of the Google account.
3. **Unlock. This erases the tablet.** Tap the build number seven times, then in the developer options turn on *OEM unlocking* and
   *USB debugging*.

   ```
   adb reboot bootloader
   fastboot flashing unlock
   ```

   Confirm on the tablet with volume up. Let Android start once.

   Without Android: hold volume up and power, and a menu offers fastboot. If fastboot stops answering, plug the cable in anew: it takes
   no more after a few questions in a row.
4. **Put TWRP in the recovery partition.** Take the one for this model and for Lenovo's own Android 10
   ([its thread at XDA](https://xdaforums.com/t/4222887/)). `fastboot boot` does not work on this tablet, so it has to be written:

   ```
   adb reboot bootloader
   fastboot --disable-verity --disable-verification flash vbmeta vbmeta.img
   fastboot flash recovery twrp.img
   fastboot reboot recovery
   ```

   `vbmeta.img` is the one of Lenovo's own firmware for this tablet. Without the second line the tablet restarts every half a minute.
   (On the first tablet the same mark was set in the file by hand, not with these two options.)
   Go to recovery at once: when Android starts in between, it encrypts everything again, and step 5 has to be repeated.

5. **In TWRP: Wipe, Format Data.** Android encrypted what is there, and Igor cannot read it. Restart into recovery once more, and
   wait a minute: TWRP's USB goes away once, half a minute after its start, and an installer that runs then breaks off.
6. **Build Igor**, in Linux or WSL. The first line is for live video from cameras and can be left out:

   ```
   tools/ffmpeg arm64 ~/work-ff ~/openigor-parts/lenovo-tb-x606f
   tools/build lenovo-tb-x606f out
   ```

7. **Put it on.** The installer first saves the partitions nothing else can bring back:

   ```
   python install.py --file out/igor-lenovo-tb-x606f.tar.gz
   ```

8. The tablet restarts. The clock should show after about a minute. When Igor has run for a few minutes it restarts once more by itself.
   From then on it starts the ordinary way, and the sensors work.

**If the screen stays dark,** leave it for twenty minutes: a start-up that does not get there is given up after a few tries, and TWRP comes
back by itself. A USB cable gives a root console meanwhile (`python tools/usbconsole.py`). What it said is in `/data/igor-os/trial.log`.

**Back to Android** (not tried yet): the installer's backup has the original `boot`. In fastboot, `fastboot flash boot boot.img`, then in
TWRP `dd if=/dev/zero of=/dev/block/by-name/para bs=32 count=1`, Wipe, Format Data, and restart to system. If TWRP is gone, put it
in again as in step 4.

## Then, one after the other

Screen and which way is up; touch in all four corners; dimming; buttons; Wi-Fi; the speaker, quietly; the microphone; Bluetooth; battery.
[The skill](../../skills/add-a-device/SKILL.md) says how each is tested. Write down what you find in this folder.
