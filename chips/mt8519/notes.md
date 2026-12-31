# MediaTek MT8519 in Amazon's Echo Dot 5 and Echo Pop

**Nobody has run Igor on this chip.** These are others' findings. Check each before relying on it. It is the close sibling of the MT8512
(`chips/mt8512/notes.md`); both descend from the MT8516 in the Echo Dot 3, on which Igor's lineage is best understood.

- **There is no way in below the bootloader. A bad write to the start-up parts is permanent.**
- There are two halves, A and B. An unlock reported for it leaves Fire OS in one and writes a recovery system (TWRP) into the other (slot B). The bootloader never goes back by itself.
- The processor and the Dot 5's kernel are 64-bit; its programs are 32-bit, so Igor for the Dot 5 is built `arm`. The Echo Pop on this chip is reported to run a 64-bit system instead.
- A driver built to match the unit's own kernel is needed for the speaker, microphones and light ring; others ship a small fix-up module (`..._hwfixup`) beside it. Nothing of theirs is in this repository.
- Wi-Fi and Bluetooth are an MT7663 over SDIO, with the patched wpa_supplicant, as on the MT8512. Never unload its driver.
