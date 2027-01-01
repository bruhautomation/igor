# Speaker and microphone

**Begin quietly.** A wrong setting can be very loud, or push direct current through a small speaker. If the
amplifier needs tuning data that protects the speaker, do not play without it.

## Finding the way through the chip

`cat /proc/asound/pcm` lists the devices: `00-01` is `/dev/snd/pcmC0D1`, `c` for capture and `p` for playback.
A sound chip starts with everything closed, so silence is normal at first and means nothing. What opens it is
in the maker's `mixer_paths.xml` or `audio_device.xml` on the device itself. **A newer kernel may name the same
switches differently:** list what there is with `amixer -c0 contents`, and look in `chips/` and `devices/` for one
with the same sound chip. Write the settings into `before_opening`, by name and in order. A setting that must wait until sound runs goes in `once_playing`.

A word is looked up in the control's own list, a number is written as it is. `twice: true` writes the other
value first, for drivers that skip a value they believe is there already.

## The form of the samples

| `format` | What it is |
|---|---|
| `s16` | 16 bits |
| `s24-packed` | 24 bits in 3 bytes |
| `s32` | 32 bits, or 24 at the upper end |
| `s32-low` | 24 bits at the lower end. Read as `s32` it is nearly silent |

`rate` may be a multiple of 48000 for the speaker and of 16000 for the microphone. `channels` is what the
device gives, `use` the ones that are microphones: many add channels that copy the speaker.
**`buffer_frames` can matter for life and death:** on some of the makers' kernels a buffer too small or too
large crashes the whole device. Look for that in the chip's notes before trying sizes.

## Tests

1. The microphone: `mic_level` in `/bench/health` moves when somebody claps, and is near 0 in a quiet room.
2. The speaker: the test ring, first at a tenth of the volume. **Ask** whether it is clear.
   With several microphones, `microphones` is how many it listens to, and `focus` turns true some seconds after the last sound it
   made. `listening_share` is what listening takes of one processor core: write it down with and without the setting **Turn towards who speaks**.
3. Both: play music and look at `echo_db`. 15 or more means that it can hear over its own music.
4. The wake word from 3 meters, in quiet and with music playing, ten times each. Write down how many it heard.

| What is heard or seen | What it often is |
|---|---|
| Static | The wrong rate or format |
| A high whistle in the recording | The microphone's supply lacks a setting for its capacitor |
| A thump whenever listening starts | `settle_ms: 300` |
| It hears itself | The microphone's gain is so high that it distorts. Lower the chip's, raise `gain` |
| Recording gives zeros | A switch on the way is still closed |
| Clicks come late or not at all | Something feeds the speaker in large pieces |
