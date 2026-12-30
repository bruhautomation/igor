# Moving a device from TECHO5 to Igor

A device that already runs [TECHO5](https://github.com/HuskerMinion/techo5) can move over your Wi-Fi. It needs no
cable and stays where it hangs or stands. [The same with more detail](https://www.bruhautomation.com/igor/devices/#move-an-echo-over-wi-fi) is
in the documentation.

| Device | Over Wi-Fi | Over USB |
|---|---|---|
| [Echo Dot, 2nd generation](../devices/amazon-biscuit) | Yes, tested | Yes, tested |
| [Vizio XR6M10](../devices/vizio-xr6m10) | No | Yes, tested |
| [Echo Show 8, 2nd generation](../devices/amazon-athena) | Yes, tested | Not tested |
| [Echo, 2nd generation](../devices/amazon-radar) | Yes, tested | Not tested |
| Echo Dot, 3rd generation | Not yet | Not yet |

**What stays:** its name, its Wi-Fi, and its place in Home Assistant with the room and the automations that use it. Microphones
that are off stay off.
**What goes:** settings TECHO5 kept for itself, such as colors and which wake word it listens for. Set those again in the Igor app:
**Compare and match** there gives it the settings of your other devices.
**If it does not work out:** a device where Igor does not stay up goes back to TECHO5 by itself. On an Echo
Show that takes up to 45 minutes.

## What you need

- A computer on the same network, with Python and an SSH key pair. `ssh-keygen -t ed25519` makes one.
- The image for the device, `openigor-<device>-....tar.gz`. The device's page, linked above, says how to build it.

## The steps

1. **Let your key in.** In Home Assistant, open Developer tools, Actions, choose `esphome.<device>_ssh_keys`, paste your
   *public* key (the `.pub` file) and run it.
2. **Turn on SSH.** On the device's page in Home Assistant, turn on its SSH switch.
3. **Send Igor.**

   ```
   python tools/install-echo.py wifi:<address of the device> openigor-<device>-....tar.gz <your private key>
   ```

   It copies the image, checks it, puts it into the system that is not running, and starts the device again. That
   takes about three minutes on an Echo or an Echo Dot, and about ten on an Echo Show.
4. **Look in the Igor page.** The device shows up there under the name it had. From now on it updates from that page.

Entities that only TECHO5 had, such as its SSH switch, stay in Home Assistant as unavailable. Delete them on the device's
page.

## Going back

Over the USB console: `slotctl rollback`, then `reboot`. That leads to TECHO5 until Igor has been updated as a whole
system once, and then to the Igor before.
