# Faces

A face is a folder with `face.json`, and the fonts and pictures it uses beside it. It is a home screen, a screensaver, or both.

```json
{
  "igor": 1,
  "name": "Sunday clock",
  "use": ["home", "screensaver"],
  "background": {"fade": ["#14202b", "#0a1016"]},
  "fonts": {"display": "Display.ttf"},
  "signs": "#8fa3b3",
  "parts": [
    {"kind": "text", "at": [60, 120, 1160, 360], "text": "{time}", "size": 340, "font": "display", "digits": true},
    {"kind": "text", "at": [60, 500, 1160, 60], "text": "{weekday}, {month} {day}", "size": 44, "color": "quiet"},
    {"kind": "icon", "at": [540, 600, 80, 80], "icon": "{sky}", "opens": "weather"},
    {"kind": "text", "at": [640, 600, 240, 80], "text": "{temp}", "size": 64, "align": "left", "opens": "weather"}
  ],
  "tall": []
}
```

**The page is 1280 by 800**, whatever the screen: it is stretched to fit, and round things stay round. `at` is left, top, width and height. Parts that
come later lie on top. A word it does not know is an error, so that a typing mistake is found.

`tall` is the same for a screen that stands upright: a page of 800 by 1280. Leave it out, and the wide one is fitted into the middle. Make one when
anybody may turn the device.

**Keep free on a home screen:** the corner at the top right (from 980, down to 84) has the battery and the signs, and the middle of the lowest 40
units the dots of the pages. Timers, music and messages lie on top of the face from 640 down, while there are any. Something may be there, as long as it may be
covered for a while: not the time. `signs` is the color of battery
and dots, for a background where gray would be lost.

A screensaver has none of these. All of it moves by a few units every minute, so that no pixel is always lit. Leave 20 at the edges, except for a
`box` or an `image` that is meant to touch them.

## Background

`{"color": "#102030"}`, `{"fade": [top, bottom]}` or `{"image": "file.jpg"}`, which fills the screen. Without one it is that of the person's own
theme. So are the colors by name: a face with only those fits every theme, light and dark. `gallery/faces/family-board` is made that way.

## Colors

`#rrggbb`, `#rrggbbaa` (the last two for how solid it is), or a name: `text`, `quiet`, `accent`, `on_accent` (on top of accent), `card`, `line`, `top`,
`low` (the background's), `bad`, `warm`.

At night, when the person has the warm night colors on, Igor turns all of them into warm ones. You do nothing for it. Look with `--show night`.

## Parts

All take `kind`, `at`, `color`, `when` and `opens`. What is in brackets may be left out.

| kind | what it is | what it takes |
|---|---|---|
| `text` | words | `text`, `size`, (`font`: `regular`, `bold` or one of `fonts`), (`align`: `left`, `middle`, `right`), (`lines`: 2 to 12 to wrap), (`caps`), (`digits`: figures of equal width, for a time that does not jump) |
| `clock` | one of Igor's own clocks | (`style`: `big`, `dial`, `words`), (`accent`) |
| `hand` | a hand, around the middle of its box | `value`, (`long`: 0 to 1 of the radius), (`back`: how far behind the middle), (`wide`) |
| `ring` | a ring that fills up | `value`, (`wide`), (`from`, `to`: degrees from the top), (`accent`: the empty rest) |
| `bar` | a bar that fills up, upward when it is higher than wide | `value`, (`round`), (`accent`: the empty rest) |
| `marks` | the lines around a clock | (`count`: 60), (`long`), (`wide`) |
| `box` | a rectangle | (`round`), (`accent`: its edge), (`wide`: of the edge) |
| `circle` | a disc | (`accent`: its edge), (`wide`) |
| `line` | a line, from the corner over width and height; these may be 0 or less | (`wide`) |
| `icon` | an icon | `icon`: `{sky}` for the weather now, or a name; a wrong one lists them all |
| `image` | a picture beside face.json | `image`, (`fit`: `whole` or `fill`) |
| `events` | the calendar's next days | (`size`: 26), (`from`: 1 begins tomorrow), (`count`: 1 is one day only), (`align`: `middle`) |
| `days` | the weather of the next days | |
| `weather` | the weather now in a line, as Igor writes it | |
| `forecast` | a card with the hours and the days, as Igor draws it | |
| `week` | the week as columns with events, and the weather over them | |

A text that is too long for its box gets smaller, and is not cut. Give it a box with room, and look with `--at 12:58`.

**Words** for `text`, in braces: `time` `hour` `minute` `second` `ampm` `weekday` `day_short` `day` `month` `month_short` `month_number` `date` `year`
`week` · `temp` `high` `low` `sky` `humidity` `rain` `wind` · `event` `event_when` · `playing` · `timer` `timer_name` · `battery` · `name`.
A text whose words all have nothing to say is not drawn. `time` follows the person's own choice of 12 or 24 hours.

**Values** for `hand`, `ring` and `bar`: `hour` (a turn in 12) `hour24` `minute` `second` `sweep` (a second hand that glides) `week` `month` `year` `humidity`
`rain` `battery` `timer`.

**`when`** shows a part only while there is a `timer`, an `event`, something `playing`, the `weather`, a `battery`, or while it is `day` or `night`. Use it for a
heading or a line that would be left alone: not every home has a calendar.

**What the person turns off.** A device has switches for the weather, the calendar, the date and the music on the home screen. What is off has nothing to say,
so its parts are gone by themselves. `calendar`, `date`, `no_weather`, `no_calendar` and `no_date` say how they stand, and `+` joins two:
`"when": "no_weather+no_calendar"`. With them a face can have the clock twice, small beside the list of events and large without it. The clocks that come with Igor
are made that way: read `gallery/faces/clock-events/face.json`. At least take away the lines and headings that would be left alone.

**`off`**: `true` keeps a part and does not show it. Igor Hub writes it when somebody takes a check mark away.

**`next`** is beside `parts`, for a home screen: `true` has the next events as cards at the lower edge, where timers and music are.

**`opens`** is where a touch leads on the home screen: `weather`, `calendar` or `room`.

## Limits

80 parts, 8 files, 6 MB in all. Fonts: TTF or OTF, 2 MB. Pictures: PNG or JPEG, up to 1920 by 1200. A device keeps 24 faces and themes.

An old Echo draws this with a slow processor. What is at the front of the list and never changes is drawn once: put background shapes first. `sweep` and
`second` cost the most; on a large ring they are fine, and five of them are not.

## What makes a good one

- The time can be read from 4 meters: figures at least 150 high.
- One thing is large, the rest is small. Two or three sizes, two typefaces at most.
- Few colors, and one that stands out. Quiet things are gray, not small.
- Things line up at the same edges. Room around them is part of the picture.
- It still looks right at 1:11 and at 12:58. The picture always has weather and events, and a real home may have neither, or have them off: read through the parts
  and see what would be left alone without them. A long name of an event gets smaller in its box, so make that one wide.
