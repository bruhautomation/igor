# Taking the lock off an Echo, 2nd generation

This comes once, before Igor, on an Echo that still runs Amazon's software. It takes about half an hour, most of it
waiting. **This Echo has no USB socket: it has to be opened, and three pads
inside connected, by soldering or with spring pins.**

**It erases the Echo, ends any warranty, and can break it for good if the power goes at the wrong moment.** Never unplug
it while something is being written. Afterwards, never put Fire OS 5 or an older unlock on it: that destroys it.

Is it the right one? The cylinder from 2017 with a cover of cloth, wood or metal that comes off, model **XC56PY** on the bottom.

**Has it been in use, on your Wi-Fi?** Try it. The unlock knows most of Amazon's versions, up to build 8888 of Fire OS 6, and says
so when it does not know yours. But keep it off the Wi-Fi until you begin. Amazon may update it to a version that cannot be unlocked.

## With an AI agent

Plug the Echo in, open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor and install Igor on the device I plugged in.

It does what follows with you.

## By yourself

[firebreak](https://github.com/bboe/firebreak) is a free program for the terminal that runs the unlock that [R0rt1z2 found and published](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-echo-2nd-gen-2017-radar.4801290/).

1. **Get it ready.** On Windows, follow [firebreak's own steps](https://github.com/bboe/firebreak#windows) in PowerShell, opened as
   administrator. On a Mac: `brew install --cask android-platform-tools` and `brew install libusb uv`. On Linux: the commands
   [on its page](https://github.com/bboe/firebreak#linux).
2. **Plug the Echo in**. The [unlock's thread](https://xdaforums.com/t/unlock-root-twrp-unbrick-amazon-echo-2nd-gen-2017-radar.4801290/)
   shows the pads for D+, D− and ground, and how to reach them. **Never connect the cable's five volts**: the Echo runs from its own power
   supply, straight into the computer, with a cable that carries data.
3. **Unlock it.**

   ```
   uvx firebreak@latest unlock
   ```

   On Windows: `uvx --managed-python firebreak@latest unlock`. It says which Echo it found, what it will do, and when to press a
   button. If it stops, run it again:
   it goes on where it was.

It is done when it says so and the Echo has started again. **Do not give it your Wi-Fi in Amazon's app.** Leave it plugged in and go
to Igor's folder, on the same computer, because the Echo lets no other one in:

```
git clone https://github.com/bruhautomation/igor
cd igor
python install.py
```

(`python3` on Mac and Linux.)

*What was tested:* Igor runs on an Echo that was unlocked this way, and came to it over Wi-Fi. Not tested yet: the installer over
the cable, on this model.


## When something is odd

| What you see | What to do |
|---|---|
| firebreak finds no Echo | Another cable, or another port on the computer itself. No hub |
| `install.py` says the Echo does not trust this computer | Use the computer that unlocked it |
| firebreak asks you to open the Echo | Only then, and only as it describes. Not sure? Stop there: nothing is broken yet |

What was in the start-up partitions before Igor is in `backups/`, where the installer put it. To go back to Amazon's
software for good: `uvx firebreak@latest stock`, with `--managed-python` as above on Windows. It puts back Fire OS 6, the version that is safe, and
erases the Echo. Nobody has tried this with an Echo that ran Igor, or looked whether Alexa works afterwards.
