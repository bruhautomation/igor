# Amazon Echo Dot, 2nd generation (2016)

The small round Echo with a flat top and a ring of twelve lights. OpenIgor replaces Amazon's software.

| Part | Works | Notes |
|---|---|---|
| Seven microphones | Yes | Hears the wake word. With loud music of its own: not measured yet |
| Speaker | Yes | |
| Light ring | Yes | Every color and movement can be chosen |
| Volume and action buttons | Yes | Each can be given other jobs |
| Microphone button | Yes | It cuts the microphones itself |
| Wi-Fi | Yes | WPA2. WPA3 does not work |
| Bluetooth | No | |
| Light sensor | No | There is no driver here for it yet |

It uses about 25 MB of its 512 MB of memory, and answers about 25 seconds after it starts.

Nobody has pressed the real buttons in a test yet, nor run it for days: they were tested by sending their signals.

## What to know before starting

- **Everything on the Echo is erased**, and it no longer works with Alexa.
- No soldering and no opening. The published unlock works over the outside USB socket.
- **Never go back to Fire OS 5 or an older unlock afterwards.** It destroys the device for good.

## Installing

OpenIgor goes on top of the small Linux that [TECHO5](https://github.com/HuskerMinion/techo5) made for this Echo
(MIT License): it starts the hardware, and keeps two systems so that a bad update goes back by itself.

1. Unlock the Echo and put TECHO5 on it, as [its Echo Dot page](https://github.com/HuskerMinion/techo5-dot)
   describes. Keep the backup it makes.
2. Save the root file system of the same release, `techo5-dot-rootfs-....tar.gz`, as
   `~/openigor-parts/amazon-biscuit/rootfs.tar.gz`. Version 1.0.119 is known to work.
3. Build: `tools/build amazon-biscuit out`, on Linux or in WSL.
4. Connect the Echo by USB and run `python tools/install-echo.py <its serial> out/openigor-amazon-biscuit-....tar.gz`.
   `python tools/usbconsole.py` lists the serials. This takes about four minutes.

An Echo that already runs TECHO5 needs no cable. In Home Assistant, run the action `esphome.<its name>_ssh_keys` with
your public SSH key and turn on its SSH switch. Then run
`python tools/install-echo.py wifi:<its address> out/openigor-amazon-biscuit-....tar.gz <your private key>`.

Its name, its Wi-Fi and its place in Home Assistant stay. If OpenIgor does not stay up, the Echo goes back to TECHO5
by itself. To go back yourself, over the console: `slotctl rollback`, then `reboot`. That
leads to TECHO5 until OpenIgor has been installed a second time, and then to the OpenIgor before.

An Echo that is not in Home Assistant yet shows up there by itself, and in the OpenIgor app.

`usbconsole.py`, which `install-echo.py` uses for USB, is for Windows. On Linux and Mac the console is a serial port: copy the image
to `/data` and run `slotctl install /data/<image>`, then `reboot`.

What the chip needs is in its [notes](../../chips/mt8163).
