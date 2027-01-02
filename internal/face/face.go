// Package face is what people draw themselves for a screen: faces, which are a home screen or a screensaver, and
// themes, which are its colors. Both are data, never a program: a device that takes one in gives it nothing but
// a place to draw. docs in skills/customize-igor/references say how they are written.
package face

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // pictures may be these
	_ "image/png"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bruhautomation/igor/internal/paint"
)

// Speaks is the version of the format.
const Speaks = 1

// How much there may be of everything.
const (
	mostParts  = 80
	mostFiles  = 8
	mostPixels = 1920 * 1200 * 2
	mostFont   = 2 << 20
	MostBytes  = 6 << 20 // of all files together
)

// Face is a home screen, a screensaver, or both. Its page is 1280 by 800 units, and 800 by 1280 for Tall.
type Face struct {
	Igor       int               `json:"igor"`
	Name       string            `json:"name"`
	Use        []string          `json:"use"` // home, screensaver
	Background Background        `json:"background"`
	Fonts      map[string]string `json:"fonts"` // a name for use in the parts, and its file
	Signs      string            `json:"signs"` // the color of the battery and the page dots, where the look's own would be lost
	Next       bool              `json:"next"`  // the next events lie at the lower edge, where the timers and the music do
	Parts      []Part            `json:"parts"`
	Tall       []Part            `json:"tall"` // for a screen that stands upright; without it the page is fitted in

	Pictures map[string]*image.RGBA `json:"-"`
	Typed    map[string]paint.Face  `json:"-"`
}

// Background is what everything lies on: a color, two that fade from top to bottom, or a picture. Without one it is
// the background of the look that is chosen.
type Background struct {
	Color string   `json:"color"`
	Fade  []string `json:"fade"`
	Image string   `json:"image"`
}

// Part is one thing on a face.
type Part struct {
	Kind   string     `json:"kind"`
	At     [4]float64 `json:"at"` // left, top, width, height
	Color  string     `json:"color"`
	Accent string     `json:"accent"` // the second color, where there is one
	When   string     `json:"when"`   // it is there only while that is so; several with "+" between them
	Off    bool       `json:"off"`    // kept, and not shown
	Opens  string     `json:"opens"`  // what a touch leads to, on the home screen

	Text   string  `json:"text"`
	Size   float64 `json:"size"`
	Font   string  `json:"font"` // regular, bold, or one of Fonts
	Align  string  `json:"align"`
	Lines  int     `json:"lines"`
	Caps   bool    `json:"caps"`
	Digits bool    `json:"digits"` // every figure as wide as the others

	Style string  `json:"style"` // of a clock: big, dial, words
	Value string  `json:"value"` // what a hand, ring or bar shows
	Wide  float64 `json:"wide"`  // how thick, in units
	Long  float64 `json:"long"`  // of a hand or a mark, 0 to 1 of the radius
	Back  float64 `json:"back"`  // how far a hand reaches behind the middle
	From  float64 `json:"from"`  // of a ring, in degrees from the top; of events, 1 begins tomorrow
	To    float64 `json:"to"`
	Count int     `json:"count"` // marks; of events, 1 is one day only
	Round float64 `json:"round"` // corners
	Icon  string  `json:"icon"`
	Image string  `json:"image"`
	Fit   string  `json:"fit"` // whole or fill
}

// Theme is the colors of everything the device draws itself.
type Theme struct {
	Igor     int               `json:"igor"`
	Name     string            `json:"name"`
	Light    bool              `json:"light"` // dark words on a light ground
	Colors   map[string]string `json:"colors"`
	Settings map[string]any    `json:"settings"` // what goes with it. The device does not apply these: who brings it does
}

// Colors are the names a part may use, and the ones a theme gives a value to.
var Colors = []string{"top", "low", "card", "line", "text", "quiet", "accent", "on_accent", "bad", "warm"}

var (
	kinds = []string{"text", "clock", "hand", "ring", "bar", "marks", "box", "circle", "line", "icon", "image", "events", "days", "weather", "forecast", "week"}
	// Words are what may stand in braces in a text.
	Words = []string{"time", "hour", "minute", "second", "ampm", "weekday", "day_short", "day", "month", "month_short", "month_number", "date", "year", "week",
		"temp", "high", "low", "sky", "humidity", "rain", "wind", "event", "event_when", "playing", "timer", "timer_name", "battery", "name"}
	// Amounts are what a hand, a ring or a bar can show, each from 0 to 1.
	Amounts = []string{"hour", "hour24", "minute", "second", "sweep", "week", "month", "year", "humidity", "rain", "battery", "timer"}
	Whens   = []string{"timer", "event", "playing", "weather", "battery", "day", "night", "calendar", "date", "no_weather", "no_calendar", "no_date"}
	named   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,23}$`)
	filed   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	braces  = regexp.MustCompile(`\{([^{}]*)\}`)
	hexes   = regexp.MustCompile(`^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

// Ink is a color written as #rrggbb or #rrggbbaa.
func Ink(s string) (paint.Ink, bool) {
	if !hexes.MatchString(s) {
		return paint.Ink{}, false
	}
	n, _ := strconv.ParseUint(s[1:], 16, 64)
	if len(s) == 9 {
		k := paint.Hex(uint32(n >> 8))
		k.A = float32(n&0xff) / 255
		return k, true
	}
	return paint.Hex(uint32(n)), true
}

func strict(doc []byte, to any) error {
	d := json.NewDecoder(bytes.NewReader(doc))
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return err
	}
	if d.More() {
		return errors.New("there is something after its end")
	}
	return nil
}

func begins(igor int, name string) error {
	if igor != Speaks {
		return fmt.Errorf(`"igor" is the version of the format, and has to be %d`, Speaks)
	}
	if n := strings.TrimSpace(name); n == "" || len(n) > 40 || n != name {
		return errors.New(`"name" has to be 1 to 40 letters`)
	}
	return nil
}

// ReadFace reads a face with its files, and says in words what is wrong with it.
func ReadFace(doc []byte, files map[string][]byte) (f *Face, err error) {
	defer func() { // a broken font or picture must not take the program along
		if r := recover(); r != nil {
			f, err = nil, fmt.Errorf("one of its files is broken: %v", r)
		}
	}()
	f = &Face{Pictures: map[string]*image.RGBA{}, Typed: map[string]paint.Face{"": paint.Regular, "regular": paint.Regular, "bold": paint.Bold}}
	if err := strict(doc, f); err != nil {
		return nil, err
	}
	if err := begins(f.Igor, f.Name); err != nil {
		return nil, err
	}
	if len(f.Use) == 0 {
		return nil, errors.New(`"use" has to name home, screensaver or both`)
	}
	for _, u := range f.Use {
		if u != "home" && u != "screensaver" {
			return nil, fmt.Errorf(`"use" cannot be %q: it is home, screensaver or both`, u)
		}
	}
	if err := sized(files); err != nil {
		return nil, err
	}
	for name, file := range f.Fonts {
		if !named.MatchString(name) || name == "regular" || name == "bold" {
			return nil, fmt.Errorf("a font cannot be called %q", name)
		}
		b := files[file]
		if b == nil {
			return nil, fmt.Errorf("the font file %q is not there", file)
		}
		if len(b) > mostFont {
			return nil, fmt.Errorf("the font file %q is larger than %d MB", file, mostFont>>20)
		}
		if f.Typed[name], err = paint.Learn(b); err != nil {
			return nil, fmt.Errorf("the font file %q cannot be read: %w", file, err)
		}
	}
	picture := func(name string) error {
		if f.Pictures[name] != nil {
			return nil
		}
		b := files[name]
		if b == nil {
			return fmt.Errorf("the picture %q is not there", name)
		}
		is, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("the picture %q cannot be read: it has to be a PNG or a JPEG", name)
		}
		if is.Width < 1 || is.Height < 1 || is.Width*is.Height > mostPixels {
			return fmt.Errorf("the picture %q is %d by %d: 1920 by 1200 is enough for every screen", name, is.Width, is.Height)
		}
		m, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("the picture %q cannot be read: %w", name, err)
		}
		to := image.NewRGBA(image.Rect(0, 0, is.Width, is.Height))
		draw.Draw(to, to.Rect, m, m.Bounds().Min, draw.Src)
		f.Pictures[name] = to
		return nil
	}
	if err := color(f.Signs); err != nil {
		return nil, fmt.Errorf("the signs: %w", err)
	}
	b := f.Background
	if n := len(b.Fade); n != 0 && n != 2 {
		return nil, errors.New(`"fade" of the background is two colors, top and bottom`)
	}
	for _, c := range append([]string{b.Color}, b.Fade...) {
		if err := color(c); err != nil {
			return nil, fmt.Errorf("the background: %w", err)
		}
	}
	if b.Image != "" {
		if err := picture(b.Image); err != nil {
			return nil, err
		}
	}
	if len(f.Parts) == 0 {
		return nil, errors.New(`there are no "parts"`)
	}
	for where, l := range map[string][]Part{"parts": f.Parts, "tall": f.Tall} {
		if len(l) > mostParts {
			return nil, fmt.Errorf("%q has %d parts: there can be %d", where, len(l), mostParts)
		}
		wide, high := 1280., 800.
		if where == "tall" {
			wide, high = high, wide
		}
		for i := range l {
			p := &l[i]
			err := p.good(f, wide, high)
			if err == nil && p.Kind == "image" {
				err = picture(p.Image)
			}
			if err != nil {
				return nil, fmt.Errorf("part %d of %q (%s): %w", i+1, where, p.Kind, err)
			}
		}
	}
	return f, nil
}

func sized(files map[string][]byte) error {
	sum := 0
	for name, b := range files {
		if !filed.MatchString(name) {
			return fmt.Errorf("a file cannot be called %q: letters, numbers, points and dashes only, and no folders", name)
		}
		sum += len(b)
	}
	if len(files) > mostFiles {
		return fmt.Errorf("there are %d files: there can be %d", len(files), mostFiles)
	}
	if sum > MostBytes {
		return fmt.Errorf("its files are %.1f MB: there can be %d", float64(sum)/(1<<20), MostBytes>>20)
	}
	return nil
}

func color(c string) error {
	if _, ok := Ink(c); ok || c == "" || slices.Contains(Colors, c) {
		return nil
	}
	return fmt.Errorf("%q is not a color: write #rrggbb, #rrggbbaa, or one of %s", c, strings.Join(Colors, ", "))
}

func (p *Part) good(f *Face, wide, high float64) error {
	one := func(what, is string, of []string) error {
		if is == "" || slices.Contains(of, is) {
			return nil
		}
		return fmt.Errorf("%q cannot be %q: it is one of %s", what, is, strings.Join(of, ", "))
	}
	if !slices.Contains(kinds, p.Kind) {
		return fmt.Errorf("there is no such kind. There are %s", strings.Join(kinds, ", "))
	}
	for _, v := range []float64{p.At[0], p.At[1], p.At[2], p.At[3], p.Size, p.Wide, p.Long, p.Back, p.From, p.To, p.Round} {
		if math.IsNaN(v) || math.Abs(v) > 4000 {
			return errors.New("one of its numbers is far too large")
		}
	}
	if p.Kind != "line" && (p.At[2] <= 0 || p.At[3] <= 0) {
		return errors.New(`"at" is left, top, width and height; the last two have to be more than 0`)
	}
	if p.At[0] < 0 || p.At[1] < 0 || p.At[0]+max(p.At[2], 0) > wide || p.At[1]+max(p.At[3], 0) > high || p.At[0]+p.At[2] < 0 || p.At[1]+p.At[3] < 0 {
		return fmt.Errorf(`"at" leaves the page, which is %.0f by %.0f`, wide, high)
	}
	for _, err := range []error{color(p.Color), color(p.Accent), one("opens", p.Opens, []string{"weather", "calendar", "room"}),
		one("align", p.Align, []string{"left", "middle", "right"}), one("style", p.Style, []string{"big", "dial", "words"}), one("fit", p.Fit, []string{"whole", "fill"})} {
		if err != nil {
			return err
		}
	}
	if p.When != "" {
		for _, w := range strings.Split(p.When, "+") {
			if err := one("when", cmp.Or(w, "+"), Whens); err != nil {
				return err
			}
		}
	}
	if p.Size < 0 || p.Wide < 0 || p.Round < 0 || p.Count < 0 || p.Count > 120 || p.Lines < 0 || p.Lines > 12 || p.Long < 0 || p.Long > 1 || p.Back < 0 || p.Back > 1 || math.Abs(p.To-p.From) > 360 {
		return errors.New("one of its numbers is out of range")
	}
	switch p.Kind {
	case "text":
		if _, ok := f.Typed[p.Font]; !ok {
			return fmt.Errorf("there is no font %q", p.Font)
		}
		if p.Text == "" || len(p.Text) > 200 {
			return errors.New(`"text" has to be 1 to 200 letters`)
		}
		if p.Size == 0 {
			return errors.New(`"size" is missing`)
		}
		for _, m := range braces.FindAllStringSubmatch(p.Text, -1) {
			if !slices.Contains(Words, m[1]) {
				return fmt.Errorf("{%s} means nothing. There are %s", m[1], strings.Join(Words, ", "))
			}
		}
	case "hand", "ring", "bar":
		if !slices.Contains(Amounts, p.Value) {
			return fmt.Errorf(`"value" has to be one of %s`, strings.Join(Amounts, ", "))
		}
	case "icon":
		if p.Icon != "{sky}" && !slices.Contains(paint.Icons(), p.Icon) {
			return fmt.Errorf("there is no icon %q. There are {sky}, %s", p.Icon, strings.Join(paint.Icons(), ", "))
		}
	}
	return nil
}

// Still says whether a part always looks the same.
func (p *Part) Still() bool {
	if p.When != "" || p.Opens != "" || p.Off {
		return false
	}
	switch p.Kind {
	case "marks", "box", "circle", "line", "image":
		return true
	case "text":
		return !braces.MatchString(p.Text)
	case "icon":
		return p.Icon != "{sky}"
	}
	return false
}

// Fill puts what there is now into a text. It is "" when it has braces and nothing is known for any of them.
func Fill(text string, of func(string) string) string {
	any, asked := false, false
	out := braces.ReplaceAllStringFunc(text, func(m string) string {
		v := of(m[1 : len(m)-1])
		any, asked = any || v != "", true
		return v
	})
	if asked && !any {
		return ""
	}
	return out
}

// Wants says whether a face shows something from the calendars.
func (f *Face) Wants() bool {
	return slices.ContainsFunc(slices.Concat(f.Parts, f.Tall), func(p Part) bool {
		return !p.Off && (p.Kind == "events" || p.Kind == "week" || slices.Contains(strings.Split(p.When, "+"), "event") || strings.Contains(p.Text, "{event"))
	})
}

// ReadTheme reads a theme. Whatever it is, words can be read in it: one where they cannot is refused.
func ReadTheme(doc []byte) (*Theme, error) {
	t := &Theme{}
	if err := strict(doc, t); err != nil {
		return nil, err
	}
	if err := begins(t.Igor, t.Name); err != nil {
		return nil, err
	}
	for name, c := range t.Colors {
		if !slices.Contains(Colors, name) {
			return nil, fmt.Errorf("there is no color %q. There are %s", name, strings.Join(Colors, ", "))
		}
		if _, ok := Ink(c); !ok {
			return nil, fmt.Errorf("the color %s cannot be %q: write #rrggbb or #rrggbbaa", name, c)
		}
	}
	for k := range t.Settings {
		if !May(k) {
			return nil, fmt.Errorf("a theme cannot change %q: only how things look and sound (%s)", k, strings.Join(may, ", "))
		}
	}
	if len(t.Colors) == 0 {
		if len(t.Settings) == 0 {
			return nil, errors.New(`there are no "colors" and no "settings"`)
		}
		return t, nil
	}
	for _, name := range []string{"top", "low", "text", "quiet", "accent", "on_accent"} {
		if c := t.Colors[name]; len(c) != 7 {
			return nil, fmt.Errorf("the color %s is missing, or can be seen through", name)
		}
	}
	for _, q := range []struct {
		a, b  string
		least float64
	}{{"text", "top", 4.5}, {"text", "low", 4.5}, {"quiet", "top", 3}, {"quiet", "low", 3}, {"accent", "top", 2}, {"accent", "low", 2}, {"on_accent", "accent", 4.5}} {
		if c := Contrast(t.Colors[q.a], t.Colors[q.b]); c < q.least {
			return nil, fmt.Errorf("%s on %s is hard to read: the contrast is %.1f, and has to be %.1f", q.a, q.b, c, q.least)
		}
	}
	return t, nil
}

// may are how the settings begin that a theme can bring along: what things look and sound like, and nothing about
// what the device hears, tells or does.
var may = []string{"look.color", "look.ground", "home.style", "clock.", "saver.kind", "saver.info", "aurora.", "stars.", "lights.", "sound.theme"}

// May says whether a theme can change a setting.
func May(key string) bool {
	return slices.ContainsFunc(may, func(m string) bool { return key == m || strings.HasSuffix(m, ".") && strings.HasPrefix(key, m) })
}

// Contrast is how well one color shows on another, 1 to 21, as the web's rules count it.
func Contrast(a, b string) float64 {
	is := func(c string) float64 {
		k, _ := Ink(c)
		f := func(v uint8) float64 {
			if s := float64(v) / 255; s > .04045 {
				return math.Pow((s+.055)/1.055, 2.4)
			} else {
				return s / 12.92
			}
		}
		return .2126*f(k.R) + .7152*f(k.G) + .0722*f(k.B)
	}
	x, y := is(a), is(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}
