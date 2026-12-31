# MediaTek MT8512 in Amazon's Echo Dot 4 and Echo 4

**Nobody has run Igor on this chip.** These are others' findings. Check each before relying on it. It is a near relative of the MT8516 in
the Echo Dot 3 (`chips/mt8516/notes.md`) and of the MT8519 in the Echo Dot 5, so what Igor does on the Dot 3 is the guide.

- **There is no way in below the bootloader. A bad write to the start-up parts is permanent.**
- There are two halves, A and B. Fire OS can stay in one. The bootloader never goes back by itself.
- The processor and the unit's kernel are 64-bit; Amazon's programs are 32-bit, so Igor is built `arm`.
- **The amplifier differs from unit to unit.** Some boards carry a TI TAS5805M, others a Maxim MAX98396. A MAX98396 starts in a safe mode that caps it about 30 dB down; that has to be cleared or it is very quiet. The two are driven differently.
- **Opening the microphone stream while Fire OS still holds its sound engine overruns the DMA and crashes the kernel.** Let go of it first.
- Wi-Fi and Bluetooth are an MT7663 over SDIO. It needs a patched wpa_supplicant to join, as the other Echo chips do. Never unload its driver.
- The unit's kernel is a 4.9. A mainline port is reported to exist, but Igor has not been built on either here.
