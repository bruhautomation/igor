package linux

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

type backlight struct {
	dir   string
	most  float64
	curve float64
	was   int
}

// OpenBacklight finds a backlight. curve bends the numbers so that half looks like half.
func OpenBacklight(curve float64) (hw.Backlight, error) {
	all, _ := filepath.Glob("/sys/class/backlight/*")
	if len(all) == 0 { // where makers of phones and tablets had it before there was a place for it
		all, _ = filepath.Glob("/sys/class/leds/lcd-backlight")
	}
	if len(all) == 0 {
		return nil, errors.New("no backlight")
	}
	most, err := number(all[0] + "/max_brightness")
	if err != nil {
		return nil, err
	}
	if curve <= 0 {
		curve = 1
	}
	return &backlight{dir: all[0], most: most, curve: curve, was: -1}, nil
}

func (b *backlight) Set(level float64) error {
	n := int(math.Round(math.Pow(min(max(level, 0), 1), b.curve) * b.most))
	if level > 0 {
		n = max(n, 1)
	}
	if n == b.was {
		return nil
	}
	b.was = n
	return os.WriteFile(b.dir+"/brightness", []byte(fmt.Sprint(n)), 0)
}

// sensor finds a sensor by the start of its name.
func sensor(name string) string {
	all, _ := filepath.Glob("/sys/bus/iio/devices/iio:device*/name")
	for _, p := range all {
		if b, _ := os.ReadFile(p); strings.HasPrefix(strings.TrimSpace(string(b)), name) {
			return filepath.Dir(p)
		}
	}
	return ""
}

type motion struct {
	name   string
	path   string  // of a driver that gives all three in one file
	one    float64 // what it gives for 1 g
	xs, ys string  // which axis, and its sign, points right and up on the upright panel
}

// OpenMotion reads an accelerometer. x and y are the sensor's axes that point to the right and to the
// top of the upright panel: "x", "-y" and so on.
func OpenMotion(name, x, y string) hw.Motion { return motion{name: name, xs: x, ys: y} }

// OpenMotionFile reads one whose driver gives x, y and z in a file of its own, in hexadecimal. one is 1 g there.
func OpenMotionFile(path string, one float64, x, y string) hw.Motion {
	return motion{path: path, one: one, xs: x, ys: y}
}

// raw gives the sensor's own three axes in g.
func (m motion) raw() (v [3]float64, ok bool) {
	if m.path != "" {
		b, _ := os.ReadFile(m.path)
		f := strings.Fields(string(b))
		if len(f) < 3 || m.one == 0 {
			return v, false
		}
		for i := range v {
			n, err := hexadecimal(f[i])
			if err != nil {
				return v, false
			}
			v[i] = n / m.one
		}
		return v, v != [3]float64{} // nothing pulls at one that sleeps
	}
	dir := sensor(m.name)
	if dir == "" {
		return v, false
	}
	scale, err := number(dir + "/in_accel_scale")
	if err != nil || scale == 0 {
		return v, false
	}
	for i, a := range []string{"x", "y", "z"} {
		n, err := number(dir + "/in_accel_" + a + "_raw")
		if err != nil {
			return v, false
		}
		v[i] = n * scale / 9.81
	}
	return v, true
}

// read gives what pulls to the panel's right, to its top and out of its front, in g.
func (m motion) read() (x, y, z float64, ok bool) {
	v, ok := m.raw()
	if !ok {
		return 0, 0, 0, false
	}
	axis := func(s string) (e [3]float64) {
		sign := 1.
		if strings.HasPrefix(s, "-") {
			s, sign = s[1:], -1
		}
		if i := strings.Index("xyz", s); i >= 0 && len(s) == 1 {
			e[i] = sign
		}
		return e
	}
	r, u := axis(m.xs), axis(m.ys)
	f := [3]float64{r[1]*u[2] - r[2]*u[1], r[2]*u[0] - r[0]*u[2], r[0]*u[1] - r[1]*u[0]} // right and up make front
	on := func(e [3]float64) float64 { return e[0]*v[0] + e[1]*v[1] + e[2]*v[2] }
	return on(r), on(u), on(f), true
}

func (m motion) Held() (hw.Turn, bool) {
	x, y, _, ok := m.read()
	if !ok {
		return 0, false
	}
	return held(x, y)
}

func (m motion) Facing() (float64, bool) {
	_, _, z, ok := m.read()
	return z, ok
}

// held is which edge points up, when one clearly does: tilted more than 30 degrees from flat, and not
// near a corner.
func held(x, y float64) (hw.Turn, bool) {
	hi, lo := max(math.Abs(x), math.Abs(y)), min(math.Abs(x), math.Abs(y))
	if hi < .5 || lo*7 > hi*4 {
		return 0, false
	}
	switch {
	case math.Abs(y) > math.Abs(x) && y > 0:
		return 0, true
	case math.Abs(y) > math.Abs(x):
		return 180, true
	case x > 0:
		return 90, true
	}
	return 270, true
}

type light struct{ name string }

// OpenLight reads a light sensor.
func OpenLight(name string) hw.Light {
	if len(colorFiles(name)) > 0 {
		return &colors{name: name}
	}
	return light{name}
}

// LightFiles are what the program writes to on a light sensor.
func LightFiles(name string) []string { return colorFiles(name) }

func (l light) Lux() (float64, error) {
	dir := sensor(l.name)
	if dir == "" {
		return 0, errors.New("no light sensor")
	}
	return number(dir + "/in_illuminance0_input")
}

type lightFile string

// OpenLightFile reads a light sensor whose driver gives the lux in a file of its own.
func OpenLightFile(path string) hw.Light { return lightFile(path) }

func (l lightFile) Lux() (float64, error) { return number(string(l)) }

type power struct {
	mu   sync.Mutex
	low  float64
	full float64
}

// OpenPower reads whatever batteries and chargers the kernel lists. low and full are the battery's
// volts when empty and full, for a rough percentage when the kernel gives none.
func OpenPower(low, full float64) hw.Power { return &power{low: low, full: full} }

var supplies = "/sys/class/power_supply"

func (p *power) Battery() (b hw.Battery, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b.Percent = -1
	all, _ := filepath.Glob(supplies + "/*")
	found := false
	for _, d := range all {
		kind, _ := os.ReadFile(d + "/type")
		if on, err := number(d + "/online"); err == nil && on > 0 {
			b.Plugged = true
		}
		if strings.TrimSpace(string(kind)) != "Battery" {
			continue
		}
		if v, err := number(d + "/voltage_now"); err == nil && v < 0 { // a gauge this model does not have
			continue
		}
		found = true
		if v, err := number(d + "/voltage_now"); err == nil {
			b.Volts = v / 1e6
		} else if v, err := number(d + "/voltage_ocv"); err == nil {
			b.Volts = v / 1e6
		}
		if v, err := number(d + "/temp"); err == nil {
			b.Celsius = v / 10
		}
		// Some kernels leave the counting to a program of the maker's, and say 0 without it.
		if v, err := number(d + "/capacity"); err == nil && (v > 0 || p.full <= p.low || b.Volts < p.low+.1) {
			b.Percent = int(v)
		} else if p.full > p.low && b.Volts > 0 {
			b.Percent = int(math.Round(100 * min(max((b.Volts-p.low)/(p.full-p.low), 0), 1)))
		}
		st, _ := os.ReadFile(d + "/status")
		b.Charging = strings.HasPrefix(string(st), "Charging")
		if b.Charging || strings.HasPrefix(string(st), "Full") {
			b.Plugged = true
		}
	}
	if !found {
		return b, errors.New("no battery")
	}
	return b, nil
}

// Boost is the processor at full speed while there is a reason: a finger on the glass, a picture that
// moves, a bell that somebody may talk over. By itself it takes a tenth of a second to speed up, which is felt.
func Boost() func(why string, on bool) {
	const p = "/sys/devices/system/cpu/cpufreq/policy0/"
	slow, err1 := os.ReadFile(p + "cpuinfo_min_freq")
	fast, err2 := os.ReadFile(p + "scaling_max_freq")
	if err1 != nil || err2 != nil {
		return nil
	}
	return boost(func(on bool) {
		v := slow
		if on {
			v = fast
		}
		_ = os.WriteFile(p+"scaling_min_freq", v, 0)
	}, 900*time.Millisecond)
}

// boost is on from the first reason until some time after the last: what a finger set going has still
// to come to rest.
func boost(set func(bool), after time.Duration) func(string, bool) {
	var mu sync.Mutex
	why := map[string]bool{}
	is, turn := false, 0
	return func(w string, on bool) {
		mu.Lock()
		defer mu.Unlock()
		if on {
			why[w] = true
			if turn++; !is {
				is = true
				set(true)
			}
			return
		}
		delete(why, w)
		if !is || len(why) > 0 {
			return
		}
		turn++
		mine := turn
		time.AfterFunc(after, func() {
			mu.Lock()
			defer mu.Unlock()
			if turn == mine && is {
				is = false
				set(false)
			}
		})
	}
}

// OpenPowerReport reads a battery that something else on the device measures: a file of lines like
// "volts 3.91", "celsius 27.5", "charging 1" and "plugged 1". A report older than two minutes is none.
func OpenPowerReport(path string, low, full float64, rests bool) hw.Power {
	return &report{path: path, low: low, full: full, rests: rests}
}

type report struct {
	path      string
	low, full float64
	rests     bool
	tends     atomic.Bool // what writes the report also hears what is asked of it
}

// Hold asks what measures the battery to pause charging, in a file beside the program's own. That one
// has the last word on what is safe.
func (p *report) Hold(pause bool) error {
	if !p.tends.Load() {
		return errors.ErrUnsupported
	}
	up, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return err
	}
	now, _, _ := strings.Cut(string(up), ".")
	what := "charge "
	if pause {
		what = "hold "
	}
	const at = "/run/igor/charge"
	if err := os.WriteFile(at+".new", []byte(what+now+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(at+".new", at)
}

func (p *report) Rests() bool { return p.rests }

func (p *report) Battery() (b hw.Battery, err error) {
	b.Percent = -1
	st, err := os.Stat(p.path)
	if err != nil {
		return b, err
	}
	if time.Since(st.ModTime()) > 2*time.Minute {
		return b, errors.New("the battery's report is old")
	}
	t, err := os.ReadFile(p.path)
	if err != nil {
		return b, err
	}
	f := strings.Fields(string(t))
	for i := 0; i+1 < len(f); i += 2 {
		if f[i] == "care" {
			p.tends.Store(true)
			if f[i+1] != "ok" {
				b.Care = f[i+1]
			}
			continue
		}
		v, err := strconv.ParseFloat(f[i+1], 64)
		if err != nil {
			continue
		}
		switch f[i] {
		case "volts":
			b.Volts = v
		case "celsius":
			b.Celsius = v
		case "charging":
			b.Charging = v > 0
		case "plugged":
			b.Plugged = v > 0
		}
	}
	if p.full > p.low && b.Volts > 0 {
		b.Percent = int(math.Round(100 * min(max((b.Volts-p.low)/(p.full-p.low), 0), 1)))
	}
	return b, nil
}
