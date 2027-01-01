# Amazon Fire HD 10 (2021)

**Nobody has started Igor on this device yet, and there is no installer for it.** This folder is a head start: what others published about
the device, checked and put in order, so that the first person with one does not begin at zero. Its chip is the MT8183 of the Echo Show 8 (2021), so Igor's own kernel for that device, with working sound, is the head start here. The best voice panel of the Fire tablets.

**What it can cost:** everything on it is erased and it no longer runs Fire OS. **The unlock bricks some units for good**, depending on a factory setting nobody can read in advance: treat it as risky. Amazon's software can sometimes be put back.

## With an AI agent

Open an AI coding agent (such as [Claude Code](https://claude.com/claude-code)) and paste:

> Clone https://github.com/bruhautomation/igor. I have an Amazon Fire HD 10 here. Tell me what is known about it, and let's see how far we get.

It reads [the notes](notes.md), looks at your device without changing anything, and asks before anything is erased.

## What is next

1. Check the label: **KFTRWI** or **KFTRPWI** (the Plus). The HD 10 of 2019 is maverick, a sister with its own way in.
2. Keep it off the Wi-Fi: the unlock is fresh and may be patched by an update.
3. Unlock it the 2026 way, knowing some units brick, as the notes say.
4. Copy its storage, then run `skills/add-a-device/scripts/survey.sh` there. It fills in what is `unknown` in `device.yaml`.
5. Start Igor from the athena kernel in `chips/mt8183/`, and go through the hardware in the skill's order.

However it ends, please [say how it went](https://github.com/bruhautomation/igor/issues/new?template=device-result.yml). The agent writes the text for you and leaves
out what is private.
