# Putting Igor on a Home Assistant Voice Preview Edition

This device has no lock, so there is nothing to take off first. It takes about five minutes. No opening, no soldering.

**It replaces the firmware the device came with**, and erases its settings and the Wi-Fi it knows. All of it is saved to your computer
first, and can be written back.

## Before you begin

- A USB-C cable that carries data. Plug the device straight into the computer.
- The name and password of your Wi-Fi. It only joins **2.4 GHz** networks.
- **Is it in Home Assistant already?** Remove it there first, under **Settings, Devices & services, ESPHome**. Automations that name it need
  its new entities afterwards. If it is in ESPHome Builder too, do not install from there again: that writes the old firmware back.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.

## By yourself

```
python install.py
```

It finds the device, asks before it erases anything, saves what is on it, writes Igor, and tells it your Wi-Fi. The first time, it gets
Espressif's free tool for such devices. If it says that it does not know what the device is, because somebody gave it another name:
`python install.py --as nabucasa-voice-pe`.

Then open **Igor** in Home Assistant: the device is under **New on your network**. New versions come over Wi-Fi.

## Going back

Either write back your own copy, from the folder `backups` that the installer made:

```
python tools/install-esp.py restore --port <port> backups/<the folder>/flash-1.bin
```

Or put the maker's newest firmware on it from [its own page](https://esphome.github.io/home-assistant-voice-pe/), in Chrome or Edge.

**Keep the copy to yourself.** Your Wi-Fi password can be in it.

## When something is odd

| What you see | What to do |
|---|---|
| No device is found | Another cable: many only charge. Then another port, without a hub |
| It does not answer on its port | Another program may be using it. Close ESPHome's page, a serial monitor, or a slicer |
| It could not join the Wi-Fi | A wrong password, or a network with 5 GHz only. Run it again |
| Home Assistant still shows the old entities | Restart the device once. They belong to the old firmware and can be deleted |
