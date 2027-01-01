package linux

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Others reads what else the kernel measures: every temperature, and what its sensors have beside the
// light and the motion. names are better ones than the kernel's, by the kernel's.
func Others(root string, names map[string]string) func() []hw.Sense {
	return func() (out []hw.Sense) {
		zones, _ := filepath.Glob(root + "/sys/class/thermal/thermal_zone*")
		for _, z := range zones {
			b, _ := os.ReadFile(z + "/type")
			kind := strings.TrimSuffix(strings.TrimSpace(string(b)), "-thermal")
			v, err := number(z + "/temp")
			if err != nil || kind == "" {
				continue
			}
			if math.Abs(v) > 1000 { // most count in thousandths
				v /= 1000
			}
			if v <= 0 || v > 150 { // nothing is connected there
				continue
			}
			name := names[kind]
			if name == "-" { // not worth showing
				continue
			}
			if name == "" {
				if name = "Temperature " + kind; strings.HasPrefix(kind, "cpu") {
					name = "Processor " + strings.Trim(strings.TrimPrefix(kind, "cpu"), "-_ ")
				}
			}
			out = append(out, heat("heat."+kind, strings.TrimSpace(name), v))
		}
		all, _ := filepath.Glob(root + "/sys/bus/iio/devices/iio:device*")
		for _, d := range all {
			b, _ := os.ReadFile(d + "/name")
			id := "." + strings.TrimSpace(string(b))
			raw := func(what string) (float64, bool) { return reading(d, what) }
			if v, ok := raw("temp"); ok {
				name := "Temperature"
				if _, err := os.Stat(d + "/in_accel_scale"); err == nil {
					name = "Motion sensor temperature"
				}
				out = append(out, heat("heat"+id, name, v/1000))
			}
			if v, ok := raw("humidityrelative"); ok {
				out = append(out, hw.Sense{ID: "humidity" + id, Name: "Humidity", Value: v / 1000, Unit: "%", Say: fmt.Sprintf("%.0f%%", v/1000)})
			}
			if v, ok := raw("pressure"); ok {
				out = append(out, hw.Sense{ID: "pressure" + id, Name: "Air pressure", Value: v * 10, Unit: "hPa", Say: fmt.Sprintf("%.0f hPa", v*10)})
			}
			if turn, ok := turning(d); ok {
				s := hw.Sense{ID: "turning" + id, Name: "Turning", Value: math.Round(turn), Unit: "°/s", Say: "Still"}
				if turn > 8 {
					s.Say = fmt.Sprintf("%.0f° a second", turn)
				}
				out = append(out, s)
			}
		}
		return out
	}
}

// reading is one of a sensor's values in the kernel's unit.
func reading(dir, what string) (float64, bool) {
	if v, err := number(dir + "/in_" + what + "_input"); err == nil {
		return v, true
	}
	v, err := number(dir + "/in_" + what + "_raw")
	if err != nil {
		return 0, false
	}
	if o, err := number(dir + "/in_" + what + "_offset"); err == nil {
		v += o
	}
	if s, err := number(dir + "/in_" + what + "_scale"); err == nil {
		v *= s
	}
	return v, true
}

// OpenNear reads the first sensor that notices something in front of it, or is nil when there is none. The
// number has no unit: it is higher the closer something is.
func OpenNear(root string) func() (float64, bool) {
	all, _ := filepath.Glob(root + "/sys/bus/iio/devices/iio:device*")
	for _, d := range all {
		for _, p := range []string{"proximity", "proximity0"} {
			if _, ok := reading(d, p); ok {
				return func() (float64, bool) { return reading(d, p) }
			}
		}
	}
	return nil
}

// OpenNearFile reads one whose driver gives the number in a file of its own.
func OpenNearFile(path string) func() (float64, bool) {
	return func() (float64, bool) {
		v, err := number(path)
		return v, err == nil
	}
}

func heat(id, name string, c float64) hw.Sense {
	return hw.Sense{ID: id, Name: name, Value: math.Round(c*10) / 10, Unit: "°C", Say: fmt.Sprintf("%.0f °C", c)}
}

// turning is how fast the device is turned, in degrees a second.
func turning(dir string) (float64, bool) {
	scale, err := number(dir + "/in_anglvel_scale")
	if err != nil {
		return 0, false
	}
	sum := 0.
	for _, a := range []string{"x", "y", "z"} {
		v, err := number(dir + "/in_anglvel_" + a + "_raw")
		if err != nil {
			return 0, false
		}
		sum += v * v
	}
	return math.Sqrt(sum) * scale * 180 / math.Pi, true
}
