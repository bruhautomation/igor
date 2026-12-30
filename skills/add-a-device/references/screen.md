# Screen and backlight

`driver: drm` is the kernel's own way to a screen (`/dev/dri/card*`; the number does not matter). `size` is the panel's own, before any
turning: many "landscape" devices have an upright panel.

1. Does the kernel know it? `cat /sys/class/drm/card*-*/{status,modes}`.
2. If not, the panel needs a driver. Its commands are in the maker's device tree, and there are generators that
   turn those into one (for Qualcomm, linux-mdss-dsi-panel-driver-generator).
3. Run `igord`. The splash and then the clock should appear, upright.

**Ask the person:** are the colors right (a red photo is red), is it the right way up, does a moving picture
tear, does it go dark and come back?

| What is seen | What it often is |
|---|---|
| Nothing, but the backlight glows | The panel's start-up commands, or its power came too late |
| Blue faces | Red and blue are swapped |
| A picture that jumps or tears | The panel wants a frame at its own moment, and it was sent early |
| It stays dark after being switched off once | It wants full brightness for 10 ms first |
| Text in the middle of the picture | The kernel's console still draws. `start` lets go of it |

**Backlight:** `curve` makes the slider feel even: 1.6 suits most. Check the lowest step in a dark room, and
that 0 is really dark.

**Speed.** `GET /bench/health` gives `screen.Mean` for the frames since the last question. Swipe with a finger
and ask again: under 17 ms is smooth. A slow processor must not sit at its lowest speed while touched.
