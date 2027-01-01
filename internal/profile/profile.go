// Package profile reads a device's folder and starts the drivers it names. It knows kinds of hardware,
// never a device.
package profile

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/hw/linux"
)

// Firmware is the driver of what a microcontroller runs by itself.
const Firmware = "firmware"

// Format is the newest device file this program understands.
const Format = 1

// Part is hardware that a driver runs.
type Part struct {
	KnownBy string `yaml:"known_by"`
	Driver  string `yaml:"driver"`
	Name    string `yaml:"name"`
	Path    string `yaml:"path"`
}

// Wire is the form a sound device wants its samples in.
type Wire struct {
	Format   string `yaml:"format"`
	Rate     int    `yaml:"rate"`
	Channels int    `yaml:"channels"`
	Use      []int  `yaml:"use"`
	Buffer   [2]int `yaml:"buffer_frames"`
	Period   int    `yaml:"period_frames"`
	Swap     bool   `yaml:"swap"`
}

func (w Wire) wire() linux.Wire {
	return linux.Wire{Format: linux.Format(w.Format), Rate: w.Rate, Channels: w.Channels, Use: w.Use, Buffer: w.Buffer, Period: w.Period, Swap: w.Swap}
}

// Lights are a device's lights.
type Lights struct {
	Part  `yaml:",inline"`
	Count int               `yaml:"count"`
	Front int               `yaml:"front"`
	Back  bool              `yaml:"counterclockwise"`
	Order string            `yaml:"order"`
	First map[string]string `yaml:"first_write"`
}

// File is device.yaml. What it does not say is hardware that is not there.
type File struct {
	Format int    `yaml:"format"`
	ID     string `yaml:"id"`
	Name   string `yaml:"name"`
	Short  string `yaml:"short"` // what people call it, such as "Echo Dot"
	Maker  string `yaml:"maker"`
	Chip   string `yaml:"chip"`
	CPU    string `yaml:"cpu"`
	Route  string `yaml:"route"`

	// Status is how far it is: described (nobody has run Igor on one yet), experimental,
	// supported, unmaintained.
	Status string   `yaml:"status"`
	Badges []string `yaml:"badges"`
	// Never lists files whose mere reading harms the device.
	Never []string `yaml:"never_read"`

	Wifi struct {
		Prefer string `yaml:"prefer"` // 2.4GHz where the other band is there, but not to be relied on
	} `yaml:"wifi"`

	Screen struct {
		Part   `yaml:",inline"`
		Size   [2]int  `yaml:"size"`
		Diag   float64 `yaml:"diagonal_in"`
		Stands string  `yaml:"stands"` // landscape and so on, for a screen that is mounted turned
	} `yaml:"screen"`
	Backlight struct {
		Part  `yaml:",inline"`
		Curve float64 `yaml:"curve"`
	} `yaml:"backlight"`
	Touch struct {
		Part `yaml:",inline"`
		Or   []string `yaml:"or_named"` // one model can come with one panel or another
		Swap bool     `yaml:"swap"`
		Flip string   `yaml:"flip"` // x, y or xy
		Max  [2]int   `yaml:"max"`
	} `yaml:"touch"`
	Speaker struct {
		Part    `yaml:",inline"`
		Wire    `yaml:",inline"`
		Queue   int          `yaml:"queue_ms"`
		Runs    bool         `yaml:"never_stops"`
		Before  []linux.Knob `yaml:"before_opening"`
		Playing []linux.Knob `yaml:"once_playing"`
		Volume  struct {
			Card     string   `yaml:"card"`
			Controls []string `yaml:"controls"`
			Full     int      `yaml:"full"`
			Range    int      `yaml:"range_db"`
		} `yaml:"volume"`
		Jack linux.Jack `yaml:"jack"`
	} `yaml:"speaker"`
	Mic struct {
		Part   `yaml:",inline"`
		Wire   `yaml:",inline"`
		Count  int          `yaml:"count"`
		Card   string       `yaml:"card"`
		Before []linux.Knob `yaml:"before_opening"`
		Settle int          `yaml:"settle_ms"`
		Gain   float64      `yaml:"gain"`
	} `yaml:"microphone"`
	Sensors struct {
		Motion struct {
			Part  `yaml:",inline"`
			Right string  `yaml:"right"`
			Up    string  `yaml:"up"`
			One   float64 `yaml:"one_g"` // what a driver with a file of its own gives for 1 g
		} `yaml:"motion"`
		Near  Part              `yaml:"near"` // where the kernel does not list it like the others
		Light Part              `yaml:"light"`
		Or    []string          `yaml:"or_light"` // other files its light can be in
		Names map[string]string `yaml:"names"`    // what the kernel's temperatures are, "-" for one that says nothing
	} `yaml:"sensors"`
	Buttons struct {
		Names []string          `yaml:"names"`
		Keys  map[uint16]string `yaml:"keys"`
	} `yaml:"buttons"`
	Vibration struct {
		Part  `yaml:",inline"`
		Least int `yaml:"least_ms"`
	} `yaml:"vibration"`
	Lights Lights `yaml:"lights"`
	Mute   struct {
		Part   `yaml:",inline"`
		Cut    []linux.Step `yaml:"cut"`
		Listen []linux.Step `yaml:"listen"`
	} `yaml:"mute"`
	Battery struct {
		Part    `yaml:",inline"`
		Present bool       `yaml:"present"`
		Volts   [2]float64 `yaml:"volts"`
		Rests   bool       `yaml:"rests"` // the cable runs the device while charging is paused
	} `yaml:"battery"`
	Camera    Eye `yaml:"camera"`
	Behind    Eye `yaml:"camera_behind"`
	Bluetooth struct {
		Driver  string `yaml:"driver"`
		Path    string `yaml:"path"`
		Address string `yaml:"address"` // a file with the unit's own, when the radio does not know it
	} `yaml:"bluetooth"`
}

// Eye is a camera.
type Eye struct {
	Part      `yaml:",inline"`
	Sensor    string     `yaml:"sensor"`
	Chain     []string   `yaml:"behind_it"`
	Place     int        `yaml:"place"`
	Connector int        `yaml:"connector"`
	Lanes     int        `yaml:"lanes"`
	Pattern   bool       `yaml:"test_pattern"`
	Size      [2]int     `yaml:"size"`
	First     string     `yaml:"first_colors"`
	Lines     int        `yaml:"longest_exposure"`
	Gain      int        `yaml:"gain_of_one"`
	Most      float64    `yaml:"most_gain"`
	Black     int        `yaml:"black"`
	Lens      linux.Lens `yaml:"lens"`
	Upright   string     `yaml:"upright"`
}

func (c Eye) camera(screen [2]int, back bool) linux.Camera {
	up, turns := hw.TurnTo(c.Upright, screen[0], screen[1])
	return linux.Camera{Upright: up, Turns: turns, Back: back, Lens: c.Lens, Mediatek: c.Driver == "mediatek", Place: c.Place, Connector: c.Connector, Lanes: c.Lanes, Pattern: c.Pattern,
		Sensor: c.Sensor, Chain: c.Chain, Size: c.Size, First: c.First, Lines: c.Lines, Gain: c.Gain, Most: c.Most, Black: c.Black}
}

// Read reads and checks a device's folder.
func Read(dir string) (*File, error) {
	b, err := os.ReadFile(filepath.Join(dir, "device.yaml"))
	if err != nil {
		return nil, err
	}
	var f File
	var all yaml.Node
	if err := yaml.Unmarshal(b, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if err := plain(&all).Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return &f, f.Check(filepath.Base(dir))
}

// generation is what a maker's name ends with and nobody says.
var generation = regexp.MustCompile(`(?i),? (\d+(st|nd|rd|th) generation|\(\d{4}\)).*$`)

// ShortName is what people call the device.
func (f *File) ShortName() string { return cmp.Or(f.Short, generation.ReplaceAllString(f.Name, "")) }

// parts are what may be just a word, "none" or "unknown", instead of a description.
var parts = []string{"screen", "backlight", "touch", "speaker", "microphone", "sensors", "lights", "buttons", "mute", "vibration", "battery", "camera", "camera_behind", "bluetooth"}

// plain leaves out the parts that are just a word.
func plain(doc *yaml.Node) *yaml.Node {
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return doc
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); {
		if v := m.Content[i+1]; slices.Contains(parts, m.Content[i].Value) && v.Kind == yaml.ScalarNode && (v.Value == "none" || v.Value == "unknown") {
			m.Content = slices.Delete(m.Content, i, i+2)
			continue
		}
		i += 2
	}
	return doc
}

// Check finds what would keep a device file from working.
func (f *File) Check(folder string) error {
	var bad []error
	say := func(ok bool, format string, a ...any) {
		if !ok {
			bad = append(bad, fmt.Errorf(format, a...))
		}
	}
	one := func(what, is string, of ...string) {
		for _, o := range of {
			if is == o {
				return
			}
		}
		bad = append(bad, fmt.Errorf("%s: driver %q is not one of %v", what, is, of))
	}
	say(f.Format >= 1 && f.Format <= Format, "format %d is not one this version understands", f.Format)
	say(f.ID != "" && (folder == "" || f.ID == folder || folder == "device"), "id %q must be the folder's name, %q", f.ID, folder)
	say(f.Name != "" && f.Maker != "", "name and maker are needed")
	say(slices.Contains([]string{"described", "experimental", "supported", "unmaintained"}, f.Status), "status: %q is not described, experimental, supported or unmaintained", f.Status)
	say(f.Status != "described" || len(f.Badges) == 0, "badges are earned on a device, and nobody has run this one")
	say(slices.Contains([]string{"linux", "android", "pc", "echo", "esphome"}, f.Route), "route: %q is not linux, android, pc, echo or esphome", f.Route)
	// A microcontroller has no kernel to hand its parts over: they are in the firmware, firmware.yaml beside this file.
	firmware := func(driver string) {
		say(driver != Firmware || f.Route == "esphome", "driver %q is for the esphome route", driver)
	}
	for _, d := range []string{f.Speaker.Driver, f.Mic.Driver, f.Lights.Driver, f.Mute.Driver} {
		firmware(d)
	}
	for what, by := range map[string]string{"screen": f.Screen.KnownBy, "touch": f.Touch.KnownBy, "speaker": f.Speaker.KnownBy, "microphone": f.Mic.KnownBy} {
		say(slices.Contains([]string{"", "measured", "listed", "vendor", "reported", "unknown"}, by), "%s: known_by %q is not measured, listed, vendor, reported or unknown", what, by)
	}
	one("screen", f.Screen.Driver, "", "drm", "fb")
	say(f.Screen.Driver == "" || f.Screen.Size[0] > 0 && f.Screen.Size[1] > 0, "screen: its size is needed")
	if _, ok := hw.TurnTo(f.Screen.Stands, 1, 2); f.Screen.Stands != "" {
		say(ok, "screen: it cannot stand %q", f.Screen.Stands)
	}
	one("backlight", f.Backlight.Driver, "", "sysfs")
	one("touch", f.Touch.Driver, "", "input")
	say(f.Touch.Driver == "" || f.Touch.Name != "", "touch: the name the kernel gives it is needed")
	one("speaker", f.Speaker.Driver, "", "alsa", Firmware)
	one("microphone", f.Mic.Driver, "", "alsa", Firmware)
	if err := f.Speaker.wire().Check(hw.Rate); err != nil {
		say(false, "speaker: %v", err)
	}
	say(len(f.Speaker.Playing)+len(f.Speaker.Before) == 0 || f.Speaker.Volume.Card != "", "speaker: its controls need the volume's card")
	say(len(f.Mic.Before) == 0 || f.Mic.Card != "", "microphone: its controls need the card")
	for _, k := range slices.Concat(f.Speaker.Before, f.Speaker.Playing, f.Mic.Before) {
		if err := k.Check(); err != nil {
			say(false, "sound: %v", err)
		}
	}
	if err := f.Mic.wire().Check(hw.MicRate); err != nil {
		say(false, "microphone: %v", err)
	}
	one("lights", f.Lights.Driver, "", "strip", "leds", Firmware)
	if f.Lights.Driver == "strip" {
		say(f.Lights.Path != "" && f.Lights.Count > 0, "lights: their file and how many there are is needed")
		say(f.Lights.Front >= 0 && f.Lights.Front < max(f.Lights.Count, 1), "lights: number %d is not one of them", f.Lights.Front)
		o := []byte(f.Lights.Order)
		slices.Sort(o)
		say(len(o) == 0 || string(o) == "bgr", "lights: the order %q is not one of r, g and b", f.Lights.Order)
	}
	one("mute", f.Mute.Driver, "", "files", "switch", Firmware)
	say(f.Mute.Driver != "switch" || f.Mute.Name != "", "mute: the name the kernel gives its button is needed")
	say(f.Mute.Driver != "files" || f.Mute.Path != "", "mute: the file that holds its state is needed")
	one("motion sensor", f.Sensors.Motion.Driver, "", "iio", "file")
	say(f.Sensors.Motion.Driver != "file" || f.Sensors.Motion.Path != "" && f.Sensors.Motion.One != 0, "motion sensor: its file and its number for 1 g are needed")
	one("proximity sensor", f.Sensors.Near.Driver, "", "file")
	say(f.Sensors.Near.Driver != "file" || f.Sensors.Near.Path != "", "proximity sensor: its file is needed")
	if m := f.Sensors.Motion; m.Driver != "" {
		say(unmeasured(m.Right) == unmeasured(m.Up), "motion sensor: one direction is measured and the other is not")
	}
	for _, a := range []string{f.Sensors.Motion.Right, f.Sensors.Motion.Up} {
		switch a {
		case "", "unknown", "x", "-x", "y", "-y", "z", "-z":
		default:
			say(f.Sensors.Motion.Driver == "", "motion sensor: %q is not an axis", a)
		}
	}
	one("light sensor", f.Sensors.Light.Driver, "", "iio", "file")
	say(f.Sensors.Light.Driver != "file" || f.Sensors.Light.Path != "", "light sensor: its file is needed")
	one("vibration", f.Vibration.Driver, "", "input")
	for what, c := range map[string]Eye{"camera": f.Camera, "camera_behind": f.Behind} {
		if one(what, c.Driver, "", "raw", "mediatek"); c.Driver == "raw" || c.Driver == "mediatek" {
			if err := c.camera(f.Screen.Size, false).Check(); err != nil {
				say(false, "%s: %v", what, err)
			}
			_, ok := hw.TurnTo(c.Upright, f.Screen.Size[0], f.Screen.Size[1])
			say(ok || c.Upright == "", "%s: upright is one of portrait, landscape, portrait-flipped, landscape-flipped", what)
		}
	}
	say(f.Behind.Driver == "" || f.Camera.Driver != "", "camera_behind: a device's only camera is its camera")
	one("battery", f.Battery.Driver, "", "sysfs", "report")
	one("bluetooth", f.Bluetooth.Driver, "", "file", "kernel", "firmware")
	say(f.Bluetooth.Driver != "file" || f.Bluetooth.Path != "", "bluetooth: the path of its file is needed")
	say(f.Battery.Driver != "report" || f.Battery.Path != "", "battery: the report's path is needed")
	say(!f.Battery.Present || f.Battery.Driver != "", "battery: a device with one needs a driver for it")
	return errors.Join(bad...)
}

// Open starts the drivers. What does not start is left out, and said in the log: a device with a dead
// sensor is still a device.
func (f *File) Open() *hw.Device {
	d := &hw.Device{ID: f.ID, Maker: f.Maker, Model: f.Name, Short: f.ShortName(), Boost: linux.Boost()}
	lack := func(what string, err error) { slog.Warn("Hardware did not start", "what", what, "err", err) }
	if f.Screen.Driver != "" {
		open := linux.OpenDRM
		if f.Screen.Driver == "fb" {
			open = linux.OpenFB
		}
		if s, err := open(f.Screen.Path); err != nil {
			lack("screen", err)
		} else {
			d.Screen, d.Stands = s, f.Screen.Stands
		}
	}
	if f.Backlight.Driver == "sysfs" {
		if b, err := linux.OpenBacklight(f.Backlight.Curve); err != nil {
			lack("backlight", err)
		} else {
			d.Backlight = b
		}
	}
	if f.Touch.Driver == "input" {
		a := linux.Axes{Swap: f.Touch.Swap, Width: f.Screen.Size[0], Height: f.Screen.Size[1], MaxX: f.Touch.Max[0], MaxY: f.Touch.Max[1]}
		for _, c := range f.Touch.Flip {
			a.FlipX, a.FlipY = a.FlipX || c == 'x', a.FlipY || c == 'y'
		}
		d.Touch = linux.OpenTouch(append([]string{f.Touch.Name}, f.Touch.Or...), a)
	}
	if len(f.Buttons.Keys) > 0 {
		d.Keys, d.Buttons = linux.OpenKeys(f.Buttons.Names, f.Buttons.Keys), f.ButtonNames()
	}
	if f.Speaker.Driver == "alsa" {
		v := f.Speaker.Volume
		wire := f.Speaker.wire()
		wire.Constant = f.Speaker.Runs
		d.Speaker = linux.OpenSpeaker(f.Speaker.Path, wire, f.Speaker.Queue*hw.Rate/1000,
			linux.Volume{Card: v.Card, Controls: v.Controls, Full: v.Full, RangeDB: v.Range}, f.Speaker.Before, f.Speaker.Playing)
		if j := f.Speaker.Jack; j.State != "" {
			linux.PlugIn(d.Speaker, &j)
			d.Jack = j.In
		}
	}
	if f.Mic.Driver == "alsa" {
		if m, err := linux.OpenMic(f.Mic.Path, f.Mic.wire(), f.Mic.Gain, time.Duration(f.Mic.Settle)*time.Millisecond, f.Mic.Card, f.Mic.Before); err != nil {
			lack("microphone", err)
		} else {
			d.Mic = m
		}
	}
	if m := f.Sensors.Motion; m.Driver == "iio" && !unmeasured(m.Right) {
		d.Motion = linux.OpenMotion(m.Name, m.Right, m.Up)
	} else if m.Driver == "file" && !unmeasured(m.Right) {
		if _, err := os.Stat(m.Path); err != nil {
			lack("motion sensor", err)
		} else {
			d.Motion = linux.OpenMotionFile(m.Path, m.One, m.Right, m.Up)
		}
	}
	if f.Sensors.Light.Driver == "iio" {
		d.Light = linux.OpenLight(f.Sensors.Light.Name)
	} else if f.Sensors.Light.Driver == "file" {
		// One model can come with one sensor or another: the first that is there.
		var err error
		for _, p := range append([]string{f.Sensors.Light.Path}, f.Sensors.Or...) {
			if _, err = os.Stat(p); err == nil {
				d.Light = linux.OpenLightFile(p)
				break
			}
		}
		if err != nil {
			lack("light sensor", err)
		}
	}
	d.Others, d.Near = linux.Others("", f.Sensors.Names), linux.OpenNear("")
	if n := f.Sensors.Near; n.Driver == "file" {
		if _, err := os.Stat(n.Path); err != nil {
			lack("proximity sensor", err)
		} else {
			d.Near = linux.OpenNearFile(n.Path)
		}
	}
	if f.Vibration.Driver == "input" {
		d.Buzzer = linux.OpenBuzzer(f.Vibration.Name, time.Duration(f.Vibration.Least)*time.Millisecond)
	}
	switch l := f.Lights; l.Driver {
	case "strip":
		if r, err := linux.OpenStrip(linux.Strip{File: l.Path, N: l.Count, Front: l.Front, Back: l.Back, Order: l.Order, First: l.First}); err != nil {
			lack("lights", err)
		} else {
			d.Ring = r
		}
	case "leds":
		if r, err := linux.OpenLamp(l.Name); err != nil {
			lack("light", err)
		} else {
			d.Ring = r
		}
	}
	if f.Mute.Driver == "files" {
		if s, err := linux.OpenShutter(linux.Shutter{State: f.Mute.Path, Cut: f.Mute.Cut, Listen: f.Mute.Listen}); err != nil {
			lack("mute button", err)
		} else {
			d.Shutter = s
		}
	}
	if f.Mute.Driver == "switch" {
		if s, err := linux.OpenSwitch(f.Mute.Name); err != nil {
			lack("mute button", err)
		} else {
			d.Shutter = s
		}
	}
	if f.Camera.Driver != "" {
		d.Camera = linux.OpenCamera(f.Camera.camera(f.Screen.Size, false))
	}
	if f.Behind.Driver != "" {
		d.Behind = linux.OpenCamera(f.Behind.camera(f.Screen.Size, true))
	}
	switch f.Bluetooth.Driver {
	case "file":
		d.Bluetooth = &hw.Radio{Open: linux.RadioFile(f.Bluetooth.Path)}
	case "kernel":
		d.Bluetooth = &hw.Radio{Open: linux.RadioFrom(linux.RadioDoor)}
	}
	if d.Bluetooth != nil && f.Bluetooth.Address != "" {
		b, _ := os.ReadFile(f.Bluetooth.Address)
		d.Bluetooth.Address = strings.Trim(string(b), " \r\n\x00")
	}
	if f.Battery.Present {
		if d.Power = linux.OpenPower(f.Battery.Volts[0], f.Battery.Volts[1]); f.Battery.Driver == "report" {
			d.Power = linux.OpenPowerReport(f.Battery.Path, f.Battery.Volts[0], f.Battery.Volts[1], f.Battery.Rests)
		}
	}
	return d
}

// unmeasured says that nobody has found out yet which way a sensor points. It is left alone until then.
func unmeasured(axis string) bool { return axis == "" || axis == "unknown" }

// Needs are the files the program must be allowed to use, so that it can run as an ordinary user.
func (f *File) Needs() (out []string) {
	add := func(p ...string) {
		for _, p := range p {
			if p != "" && !slices.Contains(out, p) && !slices.Contains(f.Never, p) {
				out = append(out, p)
			}
		}
	}
	add(f.Speaker.Path, f.Speaker.Volume.Card, f.Mic.Path, f.Mic.Card)
	if f.Lights.Driver == "strip" {
		add(f.Lights.Path)
		for name := range f.Lights.First {
			add(filepath.Join(filepath.Dir(f.Lights.Path), name))
		}
	} else if f.Lights.Driver == "leds" {
		add(filepath.Join("/sys/class/leds", f.Lights.Name, "brightness"))
	}
	add(f.Mute.Path, f.Bluetooth.Path)
	for _, s := range slices.Concat(f.Mute.Cut, f.Mute.Listen) {
		add(s.File)
	}
	if f.Sensors.Light.Driver == "iio" {
		add(linux.LightFiles(f.Sensors.Light.Name)...)
	}
	for _, c := range []Eye{f.Camera, f.Behind} {
		if c.Driver != "" {
			add(c.camera(f.Screen.Size, false).Files()...)
		}
	}
	names := append(append(slices.Clone(f.Buttons.Names), f.Touch.Name, f.Vibration.Name, f.Mute.Name), f.Touch.Or...)
	add(linux.Inputs(names...)...)
	slices.Sort(out)
	return out
}

// ButtonNames are the names of a device's buttons, the usual ones first.
func (f *File) ButtonNames() (out []string) {
	usual := []string{"power", "volume-up", "volume-down", "mute", "action"}
	for _, n := range f.Buttons.Keys {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		i, j := slices.Index(usual, a), slices.Index(usual, b)
		switch {
		case i >= 0 && j >= 0:
			return i - j
		case i >= 0:
			return -1
		case j >= 0:
			return 1
		}
		return strings.Compare(a, b)
	})
	return out
}
