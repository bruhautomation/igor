package paint

import (
	"image"
	"math"
	"strconv"
	"strings"
)

// The icons are OpenIgor's own: strokes on a field of 24 by 24, in a little language.
//
//	M x y   go there          L x y ...   lines to
//	O x y r a circle          A x y r a b an arc from a to b degrees, clockwise from the top
//	D x y r a dot
var icons = map[string]string{
	"sun":       "O 12 12 4 M 12 2 L 12 4 M 12 20 L 12 22 M 2 12 L 4 12 M 20 12 L 22 12 M 4.9 4.9 L 6.3 6.3 M 17.7 17.7 L 19.1 19.1 M 4.9 19.1 L 6.3 17.7 M 17.7 6.3 L 19.1 4.9",
	"moon":      "A 12 12 9 155 385 A 16.3 7.6 7 170 300",
	"cloud":     "A 8 14.5 4.5 180 340 A 13 10.5 5.5 285 435 A 18 15.5 3.5 10 180 M 8 19 L 18 19",
	"partly":    "O 8 8 3 M 8 1.8 L 8 2.8 M 1.8 8 L 2.8 8 M 3.6 3.6 L 4.3 4.3 M 12.4 3.6 L 11.7 4.3 A 10 17 3.5 180 340 A 14 14 4.5 285 435 A 18 17.7 2.8 10 180 M 10 20.5 L 18 20.5",
	"rain":      "A 8 10.5 4 180 340 A 13 7.5 5 285 435 A 18 11.5 3 10 180 M 8 14.5 L 18 14.5 M 8 18 L 7 21 M 13 18 L 12 21 M 18 18 L 17 21",
	"snow":      "A 8 10.5 4 180 340 A 13 7.5 5 285 435 A 18 11.5 3 10 180 M 8 14.5 L 18 14.5 D 8 18.5 1 D 13 18.5 1 D 18 18.5 1 D 10.5 21.5 1 D 15.5 21.5 1",
	"storm":     "A 8 10.5 4 180 340 A 13 7.5 5 285 435 A 18 11.5 3 10 180 M 8 14.5 L 9 14.5 M 16.5 14.5 L 18 14.5 M 13.5 12 L 10.5 17 L 14 17 L 11.5 22",
	"fog":       "M 4 8 L 20 8 M 2 12 L 16 12 M 8 16 L 22 16 M 5 20 L 17 20",
	"wind":      "M 2 9 L 13 9 A 13 6 3 180 -90 M 2 13 L 18 13 A 18 16 3 0 225 M 2 17 L 11 17 A 11 19.5 2.5 0 200",
	"bluetooth": "M 7 7.5 L 17 16.5 L 12 21 L 12 3 L 17 7.5 L 7 16.5",
	"calendar":  "M 4 5.5 L 20 5.5 L 20 20.5 L 4 20.5 L 4 5.5 M 4 10 L 20 10 M 8.5 3 L 8.5 7 M 15.5 3 L 15.5 7 D 8.5 14 1.1 D 12 14 1.1 D 15.5 14 1.1 D 8.5 17.4 1.1 D 12 17.4 1.1",
	"home":      "M 3 11 L 12 3 L 21 11 M 5.5 9.5 L 5.5 20.5 L 18.5 20.5 L 18.5 9.5 M 9.5 20.5 L 9.5 14 L 14.5 14 L 14.5 20.5",
	"image":     "M 4 4 L 20 4 L 20 20 L 4 20 L 4 4 O 9 9 1.7 M 4 17 L 9 13 L 12.5 16 L 16 11.5 L 20 15.5",
	"camera":    "M 3 7.5 L 7 7.5 L 9 4.5 L 15 4.5 L 17 7.5 L 21 7.5 L 21 19.5 L 3 19.5 L 3 7.5 O 12 13 3.8",
	"hand":      "M 8 13 L 8 5 A 9.5 5 1.5 -90 90 M 11 5 L 11 11 M 11 4 A 12.5 4 1.5 -90 90 M 14 4 L 14 11 M 14 6 A 15.5 6 1.5 -90 90 M 17 6 L 17 12 M 17 9 A 18.5 9 1.5 -90 90 M 20 9 L 20 15 A 14 15 6 90 200 M 12 20.7 L 4.5 14.5 A 5.6 13.3 1.6 220 405",
	"mic":       "M 9 6 L 9 11 A 12 11 3 90 270 M 15 11 L 15 6 A 12 6 3 -90 90 A 12 11 7 90 270 M 12 18 L 12 21.5 M 8.5 21.5 L 15.5 21.5",
	"micoff":    "M 9 9 L 9 11 A 12 11 3 130 270 M 15 9 L 15 6 A 12 6 3 -70 90 A 12 11 7 160 270 A 12 11 7 90 120 M 12 18 L 12 21.5 M 8.5 21.5 L 15.5 21.5 M 3 3 L 21 21",
	"volume":    "M 3 9.5 L 7 9.5 L 12 5 L 12 19 L 7 14.5 L 3 14.5 L 3 9.5 A 12 12 4.5 40 140 A 12 12 8.5 45 135",
	"info":      "O 12 12 9.5 M 12 11 L 12 16.5 D 12 7.6 1.1",
	"gear":      "O 12 12 3.2 O 12 12 7.4 M 12 2 L 12 4.6 M 12 19.4 L 12 22 M 2 12 L 4.6 12 M 19.4 12 L 22 12 M 4.9 4.9 L 6.8 6.8 M 17.2 17.2 L 19.1 19.1 M 4.9 19.1 L 6.8 17.2 M 17.2 6.8 L 19.1 4.9",
	"left":      "M 15 5 L 8 12 L 15 19",
	"right":     "M 9 5 L 16 12 L 9 19",
	"up":        "M 5 15 L 12 8 L 19 15",
	"down":      "M 5 9 L 12 16 L 19 9",
	"erase":     "M 8 5.5 L 21 5.5 L 21 18.5 L 8 18.5 L 2.5 12 L 8 5.5 M 11.5 9.5 L 16.5 14.5 M 16.5 9.5 L 11.5 14.5",
	"close":     "M 5 5 L 19 19 M 19 5 L 5 19",
	"check":     "M 4 12.5 L 9.5 18 L 20 6.5",
	"minus":     "M 5 12 L 19 12",
	"plus":      "M 5 12 L 19 12 M 12 5 L 12 19",
	"play":      "M 7 4.5 L 19 12 L 7 19.5 L 7 4.5",
	"pause":     "M 8 5 L 8 19 M 16 5 L 16 19",
	"stop":      "M 6 6 L 18 6 L 18 18 L 6 18 L 6 6",
	"music":     "O 6.5 17.5 3 O 17.5 15.5 3 M 9.5 17.5 L 9.5 5.5 L 20.5 3.5 L 20.5 15.5",
	"timer":     "O 12 13.5 8 M 12 9.5 L 12 13.5 L 14.5 15.5 M 9.5 2 L 14.5 2",
	"battery":   "M 3 7.5 L 18 7.5 L 18 16.5 L 3 16.5 L 3 7.5 M 21 10.5 L 21 13.5 M 6 10.5 L 6 13.5 M 9 10.5 L 9 13.5",
	"gauge":     "A 12 14 9 -115 115 M 12 14 L 16 8.5 D 12 14 1.6 M 5 18.5 L 8 18.5 M 16 18.5 L 19 18.5",
	"wifi":      "A 12 19 4.5 -45 45 A 12 19 9 -45 45 A 12 19 13.5 -43 43 D 12 19 1.4",
	"wifioff":   "A 12 19 4.5 -45 45 A 12 19 9 -45 -8 A 12 19 9 22 45 A 12 19 13.5 -43 -12 A 12 19 13.5 8 43 D 12 19 1.4 M 4 4 L 20 20",
	"power":     "A 12 13 8 40 320 M 12 3 L 12 12",
	"restart":   "A 12 12 8 60 370 M 14 1.5 L 13.6 4.3 L 16.5 5.4",
	"voice":     "M 4 10.5 L 4 13.5 M 8 7 L 8 17 M 12 3.5 L 12 20.5 M 16 8 L 16 16 M 20 10.5 L 20 13.5",
	"grid":      "M 4 4 L 10 4 L 10 10 L 4 10 L 4 4 M 14 4 L 20 4 L 20 10 L 14 10 L 14 4 M 4 14 L 10 14 L 10 20 L 4 20 L 4 14 M 14 14 L 20 14 L 20 20 L 14 20 L 14 14",
	"call":      "M 4 5 L 20 5 L 20 16 L 12 16 L 7.5 20 L 7.5 16 L 4 16 L 4 5 M 8.5 10.5 L 8.6 10.5 M 12 10.5 L 12.1 10.5 M 15.5 10.5 L 15.6 10.5",
	"everyone":  "M 3 10 L 3 14 L 6.5 14 L 14 18.5 L 14 5.5 L 6.5 10 L 3 10 M 7 14.5 L 8.5 19.5 A 14 12 4 35 145 A 14 12 7.5 40 140",
	"drop":      "M 12 2.5 L 6.4 11 A 12 15 6.9 90 305 M 12 2.5 L 17.6 11 A 12 15 6.9 54 91",
}

type stroke struct {
	pts [][2]float32
	dot float32
}

func strokes(d string) (out []stroke) {
	w := strings.Fields(d)
	num := func(i int) float32 {
		if i >= len(w) {
			return 0
		}
		v, _ := strconv.ParseFloat(w[i], 32)
		return float32(v)
	}
	arc := func(x, y, r, a, b float32) (p [][2]float32) {
		n := max(int(abs(b-a)/9), 3)
		for i := range n + 1 {
			t := float64(a+(b-a)*float32(i)/float32(n)) * math.Pi / 180
			p = append(p, [2]float32{x + r*float32(math.Sin(t)), y - r*float32(math.Cos(t))})
		}
		return p
	}
	for i := 0; i < len(w); {
		switch w[i] {
		case "M":
			out = append(out, stroke{pts: [][2]float32{{num(i + 1), num(i + 2)}}})
			i += 3
		case "O":
			out = append(out, stroke{pts: arc(num(i+1), num(i+2), num(i+3), 0, 360)})
			i += 4
		case "A":
			out = append(out, stroke{pts: arc(num(i+1), num(i+2), num(i+3), num(i+4), num(i+5))})
			i += 6
		case "D":
			out = append(out, stroke{pts: [][2]float32{{num(i + 1), num(i + 2)}}, dot: num(i + 3)})
			i += 4
		case "L":
			i++
		default:
			if len(out) > 0 {
				s := &out[len(out)-1]
				s.pts = append(s.pts, [2]float32{num(i), num(i + 1)})
			}
			i += 2
		}
	}
	return out
}

type iconKey struct {
	name string
	size int
	bold bool
}

var drawn = map[iconKey]*image.Alpha{}

func icon(name string, size int, bold bool) *image.Alpha {
	mu.Lock()
	defer mu.Unlock()
	k := iconKey{name, size, bold}
	if m := drawn[k]; m != nil {
		return m
	}
	m := image.NewAlpha(image.Rect(0, 0, size, size))
	u := float32(size) / 24
	half := .85 * u
	if bold {
		half = 1.15 * u
	}
	all := strokes(icons[name])
	for y := range size {
		for x := range size {
			fx, fy, d := float32(x)+.5, float32(y)+.5, float32(1e9)
			for _, s := range all {
				if s.dot > 0 {
					d = min(d, hypot(fx-s.pts[0][0]*u, fy-s.pts[0][1]*u)-s.dot*u+half)
				}
				for i := 1; i < len(s.pts); i++ {
					d = min(d, toLine(fx, fy, s.pts[i-1][0]*u, s.pts[i-1][1]*u, s.pts[i][0]*u, s.pts[i][1]*u))
				}
			}
			m.Pix[y*m.Stride+x] = uint8(Clamp(half+.5-d)*255 + .5)
		}
	}
	drawn[k] = m
	return m
}

// Icon draws one around a middle.
func (c *Canvas) Icon(name string, cx, cy, size float32, k Ink) {
	n := int(size)
	c.Mask(icon(name, n, false), int(cx)-n/2, int(cy)-n/2, k)
}

// Bolt draws one with thicker lines.
func (c *Canvas) IconBold(name string, cx, cy, size float32, k Ink) {
	n := int(size)
	c.Mask(icon(name, n, true), int(cx)-n/2, int(cy)-n/2, k)
}

// Icons are the names there are.
func Icons() (out []string) {
	for n := range icons {
		out = append(out, n)
	}
	return out
}
