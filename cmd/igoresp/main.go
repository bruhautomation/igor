// Command igoresp makes what the firmware for microcontrollers is built with, out of the same lists every
// other device goes by: its settings, their entities in Home Assistant, the wake words and the page.
//
//	igoresp <device folder> <out folder>
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/profile"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
)

// left are settings the firmware does not know how to follow yet.
var left = []string{"music.delay"}

type setting struct {
	web.Setting
	Default any `json:"default"`
}

type group struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Settings []setting `json:"settings"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "igoresp <device folder> <out folder>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(device, out string) error {
	f, err := profile.Read(device)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	defs, err := Defs(f)
	if err != nil {
		return err
	}
	b, err := json.Marshal(map[string]any{"groups": groups(defs)})
	if err != nil {
		return err
	}
	if err := squeeze(filepath.Join(out, "settings.json.gz"), b); err != nil {
		return err
	}
	if err := squeeze(filepath.Join(out, "page.html.gz"), web.Page()); err != nil {
		return err
	}
	if b, err = sounds(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "sounds.bin"), b, 0o644); err != nil {
		return err
	}
	if b, err = yaml.Marshal(entities(defs)); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "settings.yaml"), b, 0o644); err != nil {
		return err
	}
	return words(filepath.Join(device, "..", "..", "base", "models"), out)
}

// Defs are the settings such a device has.
func Defs(f *profile.File) ([]settings.Def, error) {
	has := func(w string) bool {
		switch w {
		case "mic":
			return f.Mic.Driver != ""
		case "speaker":
			return f.Speaker.Driver != ""
		case "ring":
			return f.Lights.Driver != ""
		case "bluetooth":
			return f.Bluetooth.Driver != "" // for sensors: such a radio plays nothing from a phone
		}
		return false
	}
	dir, err := os.MkdirTemp("", "igoresp")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	s, err := settings.Open(dir, has, f.ButtonNames()...)
	if err != nil {
		return nil, err
	}
	var out []settings.Def
	for _, d := range s.Defs() {
		switch {
		case slices.Contains(left, d.Key), d.Sound != "" && d.Sound != settings.Theme && !slices.Contains(moments, d.Key):
			continue
		case d.Sound != "" && d.Sound != settings.Theme:
			d = carried(d)
		}
		out = append(out, d)
	}
	return out, nil
}

func groups(defs []settings.Def) (out []group) {
	for _, g := range settings.Groups {
		o := group{ID: g.ID, Name: g.Name}
		for _, d := range defs {
			if d.Key == "device.name" {
				d.Default = "" // ESPHome gives each one a name of its own
			}
			if d.Group == g.ID {
				o.Settings = append(o.Settings, setting{web.Setting{Key: d.Key, Name: d.Name, Help: d.Help, Kind: d.Kind, Min: d.Min, Max: d.Max, Step: d.Step, Unit: d.Unit,
					Options: d.Options, When: d.When, Own: d.Own, Uses: d.Uses, Tip: d.Tip(), Stops: d.Stops, None: d.None}, d.Default})
			}
		}
		if len(o.Settings) > 0 {
			out = append(out, o)
		}
	}
	return out
}

// entities are the settings that Home Assistant gets too, as ESPHome wants them written.
func entities(defs []settings.Def) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for _, d := range defs {
		if d.Key == "lights.idle" {
			// The looks of the ring are the effects of the light it is for Home Assistant.
			looks, effects := map[string]string{}, []any{}
			for _, o := range d.Options {
				if o.Value != "off" {
					looks[o.Name] = o.Value
					effects = append(effects, map[string]any{"lambda": map[string]any{"name": o.Name, "update_interval": "1h", "lambda": "return;"}})
				}
			}
			out["light"] = append(out["light"], map[string]any{"platform": "igor", "id": "ring_light", "name": "Ring light", "icon": "mdi:circle-outline",
				"restore_mode": "ALWAYS_OFF", "gamma_correct": 1.0, "default_transition_length": "0s", "looks": looks, "effects": effects})
		}
		if !d.HA {
			continue
		}
		_, name, icon := ha.Entity(d)
		e := map[string]any{"platform": "igor", "key": d.Key, "name": name, "icon": icon}
		kind := "switch"
		switch d.Kind {
		case settings.Range:
			kind, e["min_value"], e["max_value"], e["step"], e["unit_of_measurement"] = "number", d.Min, d.Max, d.Step, d.Unit
		case settings.Choice, settings.Color:
			var names, values []string
			for _, o := range d.Options {
				names, values = append(names, o.Name), append(values, o.Value)
			}
			if d.Kind == settings.Color {
				names, values = append(names, ha.Custom), append(values, "")
			}
			kind, e["options"], e["values"] = "select", names, values
		case settings.Switch:
		default:
			continue
		}
		out[kind] = append(out[kind], e)
	}
	return out
}

// words puts the wake words beside a description in the form ESPHome reads, and lists them.
func words(from, out string) error {
	to := filepath.Join(out, "models")
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	all, err := filepath.Glob(filepath.Join(from, "*.tflite"))
	if err != nil {
		return err
	}
	sort.Strings(all)
	var list []map[string]any
	for _, p := range all {
		id := strings.TrimSuffix(filepath.Base(p), ".tflite")
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var j struct {
			Wake   string         `json:"wake_word"`
			Author string         `json:"author"`
			Site   string         `json:"website"`
			Micro  map[string]any `json:"micro"`
		}
		if c, err := os.ReadFile(filepath.Join(from, id+".json")); err == nil {
			if err := json.Unmarshal(c, &j); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
		if j.Wake == "" { // "stop" comes without
			j.Wake = strings.ToUpper(id[:1]) + id[1:]
		}
		if j.Site == "" { // ESPHome takes no model without
			j.Site = "https://github.com/bruhautomation/igor"
		}
		if j.Author == "" {
			j.Author = "Igor"
		}
		micro := map[string]any{"probability_cutoff": .5, "feature_step_size": 10, "sliding_window_size": 5, "tensor_arena_size": 45000, "minimum_esphome_version": "2024.7.0"}
		for k, v := range j.Micro {
			micro[k] = v
		}
		c, err := json.MarshalIndent(map[string]any{"type": "micro", "wake_word": j.Wake, "author": j.Author, "website": j.Site, "model": id + ".tflite",
			"trained_languages": []string{"en"}, "version": 2, "micro": micro}, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, id+".tflite"), b, 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, id+".json"), c, 0o644); err != nil {
			return err
		}
		e := map[string]any{"model": filepath.ToSlash(filepath.Join("models", id+".json")), "id": id}
		if id == "stop" {
			e["internal"] = true
		}
		list = append(list, e)
	}
	b, err := yaml.Marshal(map[string]any{"micro_wake_word": map[string]any{"models": list}})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "words.yaml"), b, 0o644)
}

func squeeze(path string, b []byte) error {
	var o bytes.Buffer
	z, _ := gzip.NewWriterLevel(&o, gzip.BestCompression)
	if _, err := z.Write(b); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, o.Bytes(), 0o644)
}
