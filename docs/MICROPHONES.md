# Microphones

What Igor does with what a device hears, and what each device has.

## What happens to the sound

1. **The device's own sound is taken out** while it plays something (`internal/third_party/aec`).
2. **Several microphones turn towards whoever speaks** while it plays nothing (`internal/beam`). Igor learns how the room
   sounds between them, a television for example, and how a new voice arrives at each. For each pitch it mixes them so that
   the voice stays and the least of the room gets through. Nobody has to measure where they sit. After the wake word the
   beam stays on that voice until the answer is over.
3. **Home Assistant is asked to suppress noise and to even out the level** of what it is sent.

The setting **Turn towards who speaks** switches step 2 off: then the microphones are only averaged, as before. A device
that turns out to be too slow for it does the same by itself.

**While the device itself plays**, the microphones are only averaged. The echo canceller has to know the way from the speaker
to what it listens to, and a moving beam changes that way all the time. One canceller for each microphone would solve that and costs
several times as much. Measure a real Echo first.

**The intercom** gets the average too: in a long conversation the beam would take the voice for the room.

**Amazon's own sound software is not used.** It belongs to Fire OS, which Igor replaces, and a maker's software may not be in
this repository. What is listed here is Igor's own way to the same end.

## How much it helps

Measured on 2027-01-01 **in simulated rooms, not on a device**: 48 made-up voices saying "Hey Igor" from 1.3 to 3.5 m, in rooms that
echo for 0.25 to 0.5 s, with Igor's own wake word model.

| Heard, of 48 | Average, as before | Together |
|---|---|---|
| Seven microphones in a ring, a television 12 dB quieter than the voice | 9 | 28 |
| Seven, a fan 15 dB quieter | 11 | 24 |
| Four in a square, the television | 10 | 22 |
| Two, the television | 9 | 16 |
| Seven, the television, and the same person talking just before | 8 | 10 |

The speech recognizer Whisper (base.en) got 37 % of the words of 12 commands wrong with the average of seven microphones, and 20 %
with the beam; with a louder television (6 dB quieter than the voice) 62 % and 32 %. No false alarm came up, but that was in
minutes of television and not in hours.

## What each device has

| Device | Microphones | What listens |
|---|---|---|
| `amazon-biscuit`, `amazon-radar` | 7 | All seven, together |
| `amazon-athena` | 4 | All four, together |
| `nabucasa-voice-pe` | 2 | Its own sound processor, which also takes out echo and noise |
| `lenovo-tb-x606f` | 2 | One. How the second is switched on is not known yet |
| `vizio-xr6m10` | 1 | One |
| `amazon-crumpet`, `amazon-crown`, `amazon-rook`, `amazon-donut`, `amazon-brownie` | 4, reported | Nothing yet: Igor cannot be installed on them |
| `amazon-checkers`, `amazon-cronos`, `lenovo-cd-18781y`, `lenovo-cd-24501f`, `sonoff-nspanel-pro`, `espressif-s3box3` | 2, reported | Nothing yet |
| Android, iPad and iPhone | as the system gives them | One channel, chosen by the system |

Of `amazon-rook` it is reported that it records a clean copy of what its speaker plays, and of `sonoff-nspanel-pro` that it can.
That is better for taking the echo out than reckoning when a sound was heard, and worth using when somebody brings them to life.

## Still to do

- On a real Echo: the wake word from 3 m with a television on, ten times with the setting and ten times without, and
  `listening_share` both ways.
- One echo canceller for each microphone, if the processor has room for it.
- The second microphone of `lenovo-tb-x606f`.
