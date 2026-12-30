package linux

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Some light sensors count what they see through a red, a green and a blue filter and through none, and
// leave it to the program to make lux of that, and to choose how strongly they amplify.

type colors struct {
	mu   sync.Mutex
	name string
	set  bool // it was given its measuring time
	skip bool // the amplification was just changed: the next counts may still be the old kind
	last float64
}

const (
	colorTime = "0.278" // seconds each count takes
	colorMost = 65535.0
	colorGain = "in_intensity_calibscale"
)

// colorFiles are what the program writes to on such a sensor.
func colorFiles(name string) []string {
	d := sensor(name)
	if _, err := os.Stat(d + "/in_intensity_clear_raw"); d == "" || err != nil {
		return nil
	}
	return []string{d + "/" + colorGain, d + "/in_intensity_integration_time"}
}

func (c *colors) Lux() (float64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := sensor(c.name)
	if d == "" {
		return 0, errors.New("no light sensor")
	}
	if !c.set {
		_ = os.WriteFile(filepath.Join(d, "in_intensity_integration_time"), []byte(colorTime), 0)
		c.set, c.skip = true, true
	}
	var v [6]float64
	for i, f := range []string{"in_intensity_clear_raw", "in_intensity_red_raw", "in_intensity_green_raw", "in_intensity_blue_raw", colorGain, "in_intensity_integration_time"} {
		n, err := number(filepath.Join(d, f))
		if err != nil {
			return 0, err
		}
		v[i] = n
	}
	gains := []float64{}
	b, _ := os.ReadFile(filepath.Join(d, "calibscale_available"))
	for _, f := range strings.Fields(string(b)) {
		if g, err := strconv.ParseFloat(f, 64); err == nil && g > 0 {
			gains = append(gains, g)
		}
	}
	if c.skip {
		c.skip = false
		return c.last, nil
	}
	if g := gainFor(v[0], v[4], gains); g != v[4] && os.WriteFile(filepath.Join(d, colorGain), []byte(strconv.FormatFloat(g, 'f', -1, 64)), 0) == nil {
		c.skip = true
		if v[0] >= colorMost*.98 { // blinded: what it counted says nothing but that it is bright
			return c.last, nil
		}
	}
	c.last = colorLux(v[0], v[1], v[2], v[3], v[4], v[5])
	return c.last, nil
}

// gainFor is the amplification for the next count: one step down when this one is nearly full, one up when
// there would be plenty of room.
func gainFor(clear, now float64, gains []float64) float64 {
	for i, g := range gains {
		if g != now {
			continue
		}
		if clear > colorMost*.8 && i > 0 {
			return gains[i-1]
		}
		if i+1 < len(gains) && clear*gains[i+1]/g < colorMost*.4 {
			return gains[i+1]
		}
	}
	return now
}

// colorLux makes lux of the counts, by the formula and the numbers that the maker of these sensors, ams,
// gives for the TCS34 family. What the three filters see more than none is infrared, and is taken off. The
// glass in front is not in it, so the number is a rough one until somebody measured beside a real meter.
func colorLux(clear, red, green, blue, gain, seconds float64) float64 {
	per := seconds * 1000 * gain / 446
	if per <= 0 {
		return 0
	}
	ir := max((red+green+blue-clear)/2, 0)
	return max((.09*(red-ir)+(green-ir)-.46*(blue-ir))/per, 0)
}

var _ hw.Light = (*colors)(nil)
