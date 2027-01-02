# Sounds

A sound set is a folder with `sounds.json` and a WAV file for each sound: one channel, 16 bits, 48000 a second, up to 30 seconds.

```json
{
  "igor": 1,
  "name": "Glass bells",
  "sounds": {"heard": "heard.wav", "done": "done.wav", "timer": "timer.wav"}
}
```

| name | when | good length |
|---|---|---|
| `heard`, `done` | it starts to listen; it has heard you | under 1 s. `heard` comes before every question: short and quiet |
| `sorry` | something goes wrong | 1 s |
| `timer`, `call` | a timer ends; the intercom rings. They repeat until somebody answers | 2 to 4 s, with silence at the end |
| `announce` | before an announcement | 1 to 2 s |
| `open`, `close` | a call begins and ends | under 1 s |
| `mute`, `unmute` | the microphone goes off and on | under 1 s, and two that are easy to tell apart |
| `note`, `battery`, `lost`, `back`, `start` | a message; battery low; Home Assistant gone and back; it starts | 1 s |
| `tap`, `let`, `swipe`, `step` | a finger on the screen; the volume | under 0.1 s |

What is left out keeps the sound it had.

**Make them out of notes.** The result is yours, so there is no license to think about:

```
python skills/customize-igor/scripts/tones.py heard.wav "E6 0 .5, B6 .08 .7" --voice glass --loud .4
python skills/customize-igor/scripts/tones.py timer.wav "E6 0 .9, G#6 .18 .9, B6 .36 1.2" --voice bell --length 3
```

Each note is its name, when it begins and how long it sounds. Going up asks or begins, going down ends, and a minor third down is bad news. Keep
between C5 and C7: the speaker of a small Echo has little below. Use one voice for a whole set.

**Out of a recording**, with ffmpeg:

```
ffmpeg -i in.mp3 -ac 1 -ar 48000 -sample_fmt s16 -t 4 -map_metadata -1 -bitexact -fflags +bitexact timer.wav
```

Sounds of films, games and phones belong to somebody, and cannot be shared. Recordings from freesound.org and the like can when their license is CC0
or CC-BY: name them under `credits` in `about.json`.

You cannot hear them. Put them on the device, and ask the person to listen: the device's settings have them under **Sounds**, each with a button to play it.

`igor.py picture` draws the waves of all of them, which is the screenshot of a set. That needs Go. Without it, a screenshot of a sound program does.

With Igor Hub none of this is needed to change a few sounds of a set: in the Library, under **Sounds**, somebody makes their own copy of any set and chooses
a sound for each moment. Files of their own go in under **Your own sounds** first. To share it, **Download to share** gives the files in the gallery's format.
