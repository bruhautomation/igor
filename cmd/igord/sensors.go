package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/web"
)

// senses is everything the device measures, as it is now.
func (g *igor) senses() web.Senses {
	out := web.Senses{Night: g.set.Night(time.Now())}
	add := func(s hw.Sense) { out.All = append(out.All, s) }
	d := g.dev
	if d.Light != nil {
		s := hw.Sense{ID: "light", Name: "Light", Say: "No reading"}
		if v, err := d.Light.Lux(); err == nil {
			dark, turns := g.set.Dim()
			out.Dark = &web.Dark{Is: dark, Below: g.set.Dusk(), Above: g.set.Dawn()}
			if !turns.IsZero() {
				out.Dark.Turns = max(math.Ceil(time.Until(turns).Seconds()), 1)
			}
			s.Value, s.Unit, s.Say = v, "lux", lux(v)
			if g.set.Str("night.by") == "dark" {
				s.More = map[bool]string{true: "Dark enough for night mode", false: "Too light for night mode"}[dark]
			}
		}
		add(s)
	}
	if d.Motion != nil {
		s := hw.Sense{ID: "motion", Name: "Position", Say: "No reading"}
		if z, ok := d.Motion.Facing(); ok {
			turn, clear := d.Motion.Held()
			s.Value = math.Round(math.Asin(min(max(z, -1), 1)) * 180 / math.Pi)
			way := "portrait"
			if d.Screen != nil {
				way = turn.Way(d.Screen.Size())
			}
			s.Unit, s.Say, s.More = "°", held(z, way, clear), lean(s.Value)
		}
		add(s)
	}
	if d.Near != nil {
		if v, ok := d.Near(); ok {
			add(hw.Sense{ID: "near", Name: "Proximity", Value: v, Say: map[bool]string{true: "Something is close", false: "Nothing close"}[g.close.Load()], More: fmt.Sprintf("Reads %.0f. It goes up as something comes closer to the glass", v)})
		}
	}
	if d.Jack != nil {
		add(hw.Sense{ID: "jack", Name: "Headphone jack", Say: map[bool]string{true: "Plugged in", false: "Nothing plugged in"}[d.Jack()], More: "What is plugged in there plays instead of the speaker"})
	}
	if d.Bluetooth != nil {
		add(g.radio.sense())
	}
	if d.Power != nil {
		s := hw.Sense{ID: "battery", Name: "Battery", Say: "No reading"}
		var warm *hw.Sense
		if b, err := d.Power.Battery(); err == nil {
			s.Value, s.Unit, s.Say = float64(b.Percent), "%", fmt.Sprintf("%d%%", b.Percent)
			if b.Percent < 0 {
				s.Value, s.Unit, s.Say = b.Volts, "V", fmt.Sprintf("%.2f V", b.Volts)
			}
			var more []string
			if b.Volts > 0 {
				more = append(more, fmt.Sprintf("%.2f V", b.Volts))
			}
			if t, ok := g.say["battery_status"]; ok && t.Get() != "" {
				more = append(more, t.Get())
			} else if b.Plugged {
				more = append(more, "Plugged in")
			} else {
				more = append(more, "On battery")
			}
			s.More = strings.Join(more, " · ")
			if c := b.Celsius; c != 0 && !math.IsNaN(c) {
				warm = &hw.Sense{ID: "heat.battery", Name: "Battery temperature", Value: c, Unit: "°C", Say: fmt.Sprintf("%.0f °C", c)}
			}
		}
		add(s)
		if warm != nil {
			add(*warm)
		}
	}
	if g.ears != nil {
		v := g.ears.Level()
		s := hw.Sense{ID: "sound", Name: "Sound", Value: math.Round(v * 100), Unit: "%", Say: loudness(v)}
		if g.set.Is("voice.mute") {
			s.Value, s.Say, s.More = 0, "Off", "The microphone is off"
		}
		add(s)
	}
	if d.Others != nil {
		for _, s := range d.Others() {
			add(s)
		}
	}
	if v, ok := g.wifi(); ok {
		add(hw.Sense{ID: "wifi", Name: "Wi-Fi signal", Value: v, Unit: "dBm", Say: strength(v), More: fmt.Sprintf("%.0f dBm", v)})
	}
	return out
}

func lux(v float64) string {
	if v < 10 {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " lux"
	}
	return fmt.Sprintf("%.0f lux", v)
}

func held(z float64, way string, clear bool) string {
	switch {
	case z > .93:
		return "On its back"
	case z < -.93:
		return "On its face"
	case !clear:
		return "Between two sides"
	}
	return map[string]string{"portrait": "Portrait", "landscape": "Landscape", "portrait-flipped": "Portrait, upside down", "landscape-flipped": "Landscape, upside down"}[way]
}

// lean says how far the screen looks up or down, in degrees.
func lean(deg float64) string {
	switch {
	case deg > 4 && deg < 70:
		return fmt.Sprintf("Leans back %.0f°", deg)
	case deg < -4 && deg > -70:
		return fmt.Sprintf("Leans forward %.0f°", -deg)
	}
	return ""
}

func loudness(v float64) string {
	switch {
	case v < .02:
		return "Quiet"
	case v < .15:
		return "Some sound"
	}
	return "Loud"
}

func strength(dbm float64) string {
	switch {
	case dbm > -60:
		return "Strong"
	case dbm > -72:
		return "Good"
	case dbm > -80:
		return "Weak"
	}
	return "Very weak"
}
