# Themes

A theme is a folder with `theme.json`. It gives everything Igor draws its colors: home screen, settings, weather, calendar, voice. The panels have
looks of their own (`look:` in a panel).

```json
{
  "igor": 1,
  "name": "Deep sea",
  "light": false,
  "colors": {
    "top": "#08263a", "low": "#03121d",
    "card": "#0f3349", "line": "#1f4c66",
    "text": "#eaf6fb", "quiet": "#8fb4c6",
    "accent": "#ff8a6b", "on_accent": "#2a0d05",
    "bad": "#ff6b6b", "warm": "#ffb35c"
  },
  "settings": {"clock.face": "dial", "saver.kind": "aurora"}
}
```

| color | where |
|---|---|
| `top`, `low` | the background, from top to bottom |
| `card`, `line` | what lies on it, and edges |
| `text`, `quiet` | words, and words that matter less |
| `accent`, `on_accent` | what is on or chosen, and words on top of it |
| `bad`, `warm` | something is wrong, and a warning |

`top`, `low`, `text`, `quiet`, `accent` and `on_accent` are needed. `light` is true for dark words on a light ground.

Igor refuses a theme that is hard to read, and says which pair it is: words need a contrast of 4.5, quiet words 3, the accent 2. Do not go around
that by making everything white. Move the color until it holds.

Look at more than the home screen: `--show weather` and `--show calendar`.

`settings` are other choices that belong to the theme, and may be left out. Only how things look and sound: `clock.…`, `saver.kind`, `saver.info`, `home.style`,
`aurora.…`, `stars.…`, `lights.…`, `look.color`, `look.ground`, `sound.theme`. `igor.py use` sets them, and `undo` brings back what was there. The
person can lose a choice they like by this: name them before you use it.

**An Echo Dot has only its ring of lights.** A theme for it has no `colors` and only `lights.…` in `settings`. Its screenshot is a photo of the lit ring,
on a plain background. The names and choices of all settings: `GET /api/state?all=1` on the device, which `igor.py` uses too.
