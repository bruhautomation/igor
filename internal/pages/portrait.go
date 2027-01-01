package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Portrait draws a page of a layout without Home Assistant: every thing it names is made up, so that nobody's home is
// seen. Icons finds the paths of icons; without it there are none.
func Portrait(text string, page, w, h int, at time.Time, icons func(context.Context, []string) (map[string]string, error)) ([]byte, error) {
	l, _ := Pretend(os.DevNull) // it is empty, and that is fine
	if icons == nil {
		icons = func(context.Context, []string) (map[string]string, error) { return nil, nil }
	}
	l.Icons = icons
	dir, err := os.MkdirTemp("", "igor") // it keeps its icons there
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	b, err := Open(dir, l)
	if err != nil {
		return nil, err
	}
	b.now = func() time.Time { return at }
	doc, err := b.Read(text)
	if err != nil {
		return nil, err
	}
	l.is.loc = at.Location()
	// What a layout says about a thing that is not there is less than what it says when it is, so it is asked twice.
	for range 2 {
		all, err := b.Uses("", doc)
		if err != nil {
			return nil, err
		}
		for i, id := range all {
			if l.is.things[id] == nil {
				l.is.things[id] = madeUp(id, i)
			}
		}
	}
	return b.Picture(doc, page, w, h)
}

// madeUp is a thing with a likely state.
func madeUp(id string, i int) *row {
	kind, name, _ := strings.Cut(id, ".")
	name = strings.ReplaceAll(name, "_", " ")
	r := &row{s: "on", a: map[string]any{"friendly_name": strings.ToUpper(name[:min(1, len(name))]) + name[min(1, len(name)):]}}
	set := func(s, a string) {
		r.s = s
		_ = json.Unmarshal([]byte(a), &r.a)
	}
	switch kind {
	case "light":
		set("on", fmt.Sprintf(`{"supported_color_modes": ["color_temp"], "min_color_temp_kelvin": 2000, "max_color_temp_kelvin": 6500, "color_temp_kelvin": 2700, "brightness": %d}`, []int{92, 166, 217, 128}[i%4]))
	case "switch", "input_boolean":
		r.s = []string{"on", "off"}[i%2]
	case "fan":
		set("on", `{"percentage": 40, "percentage_step": 1, "supported_features": 1}`)
	case "cover":
		set("open", `{"current_position": 70, "supported_features": 15}`)
	case "lock":
		r.s = "locked"
	case "alarm_control_panel":
		set("disarmed", `{"supported_features": 3}`)
	case "climate":
		set("heat", `{"current_temperature": 70, "temperature": 71, "hvac_modes": ["off", "heat", "cool"], "hvac_action": "heating", "min_temp": 45, "max_temp": 95, "target_temp_step": 1, "supported_features": 1}`)
	case "media_player":
		set("playing", `{"media_title": "Slow River", "media_artist": "The Porch Lights", "volume_level": 0.35, "supported_features": 8320575}`)
	case "weather":
		set("partlycloudy", `{"temperature": 71, "temperature_unit": "°F", "humidity": 48, "supported_features": 1}`)
	case "binary_sensor":
		r.s = "off"
	case "sensor":
		set(fmt.Sprint([]int{71, 48, 64, 12}[i%4]), `{"unit_of_measurement": ""}`)
	case "person":
		r.s = "home"
	case "scene", "script":
		r.s = "off"
	}
	return r
}
