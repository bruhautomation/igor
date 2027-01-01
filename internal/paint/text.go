package paint

import (
	"crypto/sha256"
	"embed"
	"errors"
	"image"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/*/*.ttf
var files embed.FS

// Face is a typeface.
type Face int

const (
	Regular Face = iota
	Bold
)

// mostLearned is how many typefaces can be brought along.
const mostLearned = 30

var (
	mu    sync.Mutex
	fonts [2 + mostLearned]*opentype.Font
	known = map[[32]byte]Face{} // the ones that were learned
	faces = map[faceKey]font.Face{}
	words = map[wordKey]*word{}
	held  int
)

type faceKey struct {
	f    Face
	size float32
}

type wordKey struct {
	faceKey
	text string
}

type word struct {
	mask *image.Alpha
	wide float32
}

func init() {
	for i, name := range []string{"inter/Regular", "inter/Bold"} {
		b, err := files.ReadFile("fonts/" + name + ".ttf")
		if err != nil {
			panic(err)
		}
		if fonts[i], err = opentype.Parse(b); err != nil {
			panic(err)
		}
	}
}

// Learn takes in a typeface, a TrueType or OpenType file, for as long as the program runs.
func Learn(b []byte) (Face, error) {
	sum := sha256.Sum256(b)
	mu.Lock()
	defer mu.Unlock()
	if f, is := known[sum]; is {
		return f, nil
	}
	if len(known) >= mostLearned {
		return 0, errors.New("there are too many typefaces. Start the device again")
	}
	is, err := opentype.Parse(b)
	if err != nil {
		return 0, err
	}
	if _, err := opentype.NewFace(is, &opentype.FaceOptions{Size: 20, DPI: 72}); err != nil {
		return 0, err
	}
	f := Face(2 + len(known))
	fonts[f], known[sum] = is, f
	return f, nil
}

func face(k faceKey) font.Face {
	f := faces[k]
	if f == nil {
		if len(faces) > 80 {
			clear(faces)
		}
		f, _ = opentype.NewFace(fonts[k.f], &opentype.FaceOptions{Size: float64(k.size), DPI: 72, Hinting: font.HintingNone})
		faces[k] = f
	}
	return f
}

// Width is how wide words are.
func Width(f Face, size float32, text string) float32 {
	mu.Lock()
	defer mu.Unlock()
	return float32(font.MeasureString(face(faceKey{f, size}), text)) / 64
}

func get(f Face, size float32, text string) *word {
	mu.Lock()
	defer mu.Unlock()
	k := wordKey{faceKey{f, size}, text}
	if w := words[k]; w != nil {
		return w
	}
	if held > 12<<20 {
		clear(words)
		held = 0
	}
	t := face(k.faceKey)
	m := t.Metrics()
	wide := font.MeasureString(t, text)
	pad := int(size/6) + 2
	mask := image.NewAlpha(image.Rect(-pad, -m.Ascent.Ceil()-2, wide.Ceil()+pad, m.Descent.Ceil()+2))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: t, Dot: fixed.Point26_6{}}
	d.DrawString(text)
	w := &word{mask, float32(wide) / 64}
	words[k] = w
	held += len(mask.Pix)
	return w
}

// Text writes words. x is their start, middle or end as at is 0, .5 or 1; y is the middle of a capital.
// It answers how wide they are.
func (c *Canvas) Text(f Face, size float32, text string, x, y, at float32, k Ink) float32 {
	if text == "" {
		return 0
	}
	w := get(f, size, text)
	c.Mask(w.mask, int(math.Round(float64(x-w.wide*at))), int(math.Round(float64(y+size*.364))), k)
	return w.wide
}

// Digit is how wide Digits makes a text.
func Digit(f Face, size float32, text string) (total float32) {
	cell := Width(f, size, "0")
	for _, r := range text {
		if r >= '0' && r <= '9' {
			total += cell
		} else {
			total += Width(f, size, string(r))
		}
	}
	return total
}

// Digits writes a time so that it does not jump as its numbers change: every digit has the same room.
func (c *Canvas) Digits(f Face, size float32, text string, x, y, at float32, k Ink) float32 {
	cell, total := Width(f, size, "0"), Digit(f, size, text)
	x -= total * at
	for _, r := range text {
		s := string(r)
		if r >= '0' && r <= '9' {
			c.Text(f, size, s, x+cell/2, y, .5, k)
			x += cell
		} else {
			x += c.Text(f, size, s, x, y-map[bool]float32{true: size * .045}[r == ':'], 0, k)
		}
	}
	return total
}

// Fit shortens words to the room there is.
func Fit(f Face, size float32, text string, room float32) string {
	if Width(f, size, text) <= room {
		return text
	}
	r := []rune(text)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if s := strings.TrimRight(string(r), " ,.") + "…"; Width(f, size, s) <= room {
			return s
		}
	}
	return "…"
}

// Wrap breaks words into lines, at most of them, the last one shortened.
func Wrap(f Face, size float32, text string, room float32, most int) (out []string) {
	line := ""
	all := strings.Fields(text)
	for i, w := range all {
		next := strings.TrimSpace(line + " " + w)
		if line != "" && Width(f, size, next) > room {
			if len(out) == most-1 {
				return append(out, Fit(f, size, line+" "+strings.Join(all[i:], " "), room))
			}
			out, line = append(out, line), w
			continue
		}
		line = next
	}
	if line != "" {
		out = append(out, Fit(f, size, line, room))
	}
	return out
}

// Block writes lines around a middle, y.
func (c *Canvas) Block(f Face, size float32, lines []string, x, y, at, gap float32, k Ink) {
	y -= gap * float32(len(lines)-1) / 2
	for _, l := range lines {
		c.Text(f, size, l, x, y, at, k)
		y += gap
	}
}
