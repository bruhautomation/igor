package settings

import "strings"

// action is something a swipe, a button or a movement can do.
type action struct{ value, name, needs string }

// Everything there is to choose from. The program does them in ui.Shell.Act and in igord's act.
var acts = []action{
	{"nothing", "Nothing", ""},
	{"screen", "Screen on or off", "screen"},
	{"panel", "Quick panel", "screen"},
	{"home", "Go home", "screen"},
	{"weather", "Weather", "screen"},
	{"calendar", "Calendar", "screen"},
	{"room", "Room page", "screen"},
	{"next", "Next page", "screen"},
	{"previous", "Page before", "screen"},
	{"saver", "Screensaver", "screen"},
	{"photo-next", "Next photo", "screen"},
	{"photo-back", "Photo before", "screen"},
	{"settings", "Settings", "screen"},
	{"off", "Screen off", "screen"},
	{"wake", "Screen on", "screen"},
	{"night", "Night mode", "screen"},
	{"brighter", "Brighter", "screen"},
	{"darker", "Darker", "screen"},
	{"talk", "Talk", "mic"},
	{"intercom", "Intercom", "mic"},
	{"broadcast", "Talk to everyone", "mic"},
	{"mute", "Microphone on or off", "mic"},
	{"volume-up", "Louder", "speaker"},
	{"volume-down", "Quieter", "speaker"},
	{"play", "Play or pause", "speaker"},
	{"stop", "Stop all sound", "speaker"},
	{"power-menu", "Restart or power off", "screen"},
	{"restart", "Restart", ""},
}

// actionsFor is what this device can do, out of them.
func actionsFor(has func(string) bool, more ...string) []Option {
	var out []Option
	for _, a := range acts {
		if a.needs == "" || has == nil || has(a.needs) {
			out = append(out, Option{Value: a.value, Name: a.name})
		}
	}
	return append(out, opts(more...)...)
}

// buttonNames are the ones with a name of their own; others are called what the device's folder calls them.
var buttonNames = map[string]string{"power": "Power", "volume-up": "Volume up", "volume-down": "Volume down", "mute": "Mute", "action": "Action"}

// what a button does until it is told otherwise: press, double press, hold.
var buttonDoes = map[string][3]string{
	"power": {"screen", "nothing", "panel"}, "volume-up": {"volume-up", "nothing", "repeat"}, "volume-down": {"volume-down", "nothing", "repeat"},
	"mute": {"mute", "nothing", "nothing"}, "action": {"talk", "nothing", "nothing"},
}

// what a button does while the screensaver shows, where that is something else: press, hold.
var buttonRests = map[string][2]string{"volume-up": {"photo-next", "nothing"}, "volume-down": {"photo-back", "nothing"}}

// ButtonDoes is what a press, a double press or a hold of a button is for. rests is what the screen
// shows while nobody uses it: "" for nothing, "photos", or another screensaver.
func (s *Store) ButtonDoes(b, kind, rests string) string {
	awake := s.Str("button." + b + "." + kind)
	if rests == "" || kind == "double" {
		return awake
	}
	press := s.Str("button." + b + ".saver.press")
	if strings.HasPrefix(press, "photo-") && rests != "photos" {
		return awake // no photos to turn: the button stays what it is
	}
	if v := s.Str("button." + b + ".saver." + kind); v != "" && v != "same" {
		return v
	}
	return awake
}

// Buttons are the settings for a device's buttons, by the names its folder gives them.
func Buttons(names []string, has func(string) bool) (out []Def) {
	for _, b := range names {
		name := ButtonName(b)
		tell := []string{"ha", "Only tell Home Assistant"}
		does, ok := buttonDoes[b]
		if !ok {
			does = [3]string{"ha", "nothing", "nothing"}
		}
		for i, k := range []struct{ id, says string }{{"press", ": press"}, {"double", ": press twice"}, {"hold", ": hold"}} {
			o := actionsFor(has, tell...)
			if k.id == "hold" {
				o = actionsFor(has, append(tell, "repeat", "Repeat")...)
			}
			def := does[i]
			if !knows(o, def) {
				def = "ha"
			}
			out = append(out, Def{Key: "button." + b + "." + k.id, Group: "buttons", Name: name + k.says, Kind: Choice, Default: def, Options: o})
		}
		if has != nil && !has("screen") {
			continue
		}
		rests, ok := buttonRests[b]
		if !ok {
			rests = [2]string{"same", "same"}
		}
		for i, k := range []struct{ id, says string }{{"press", ": press, in the screensaver"}, {"hold", ": hold, in the screensaver"}} {
			o := append([]Option{{Value: "same", Name: "The same as always"}}, actionsFor(has, tell...)...)
			out = append(out, Def{Key: "button." + b + ".saver." + k.id, Group: "buttons", Name: name + k.says, Kind: Choice, Default: rests[i], Options: o})
		}
	}
	return out
}

// ButtonName is what a button is called on the screen.
func ButtonName(b string) string {
	if n := buttonNames[b]; n != "" {
		return n
	}
	n := strings.ReplaceAll(b, "-", " ")
	return strings.ToUpper(n[:1]) + n[1:]
}

func knows(o []Option, v string) bool {
	for _, p := range o {
		if p.Value == v {
			return true
		}
	}
	return false
}
