package settings

// Everything that can be set, described once. The settings screens, the web page and what Home Assistant
// is offered are all made from this list, so a new setting is one entry here.

// Kind is what a setting holds.
type Kind string

const (
	Switch Kind = "switch" // bool
	Range  Kind = "range"  // a number between Min and Max
	Choice Kind = "choice" // one of Options
	Many   Kind = "many"   // any of Options, as a comma-separated string
	Time   Kind = "time"   // minutes after midnight
	Text   Kind = "text"
)

// Option is one of a choice.
type Option struct{ Value, Name string }

// Def describes one setting.
type Def struct {
	Key, Group string
	Name, Help string
	Kind       Kind
	Default    any
	Min, Max   float64
	Step       float64
	Unit       string
	Options    []Option
	// When hides it unless another setting has one of these values: "key=a|b".
	When string
	// Needs is hardware without which it makes no sense: screen, light, motion, mic, speaker, buzzer.
	Needs string
	// Acts makes its options everything a swipe or a button can do on this device.
	Acts bool
	// HA offers it to Home Assistant too.
	HA bool
}

// Groups are the settings' pages, in order.
var Groups = []struct{ ID, Name, Icon, Line string }{
	{"screensaver", "Screensaver", "image", "What shows when nobody is using it"},
	{"display", "Display", "sun", "Brightness, colors and night"},
	{"home", "Home screen", "home", "Clock, weather and where it returns to"},
	{"gestures", "Gestures", "hand", "What swipes and taps do"},
	{"buttons", "Buttons", "power", "What the device's own buttons do"},
	{"lights", "Lights", "sun", "The ring that shows it is listening"},
	{"voice", "Voice", "mic", "Wake words and replies"},
	{"sound", "Sound and touch", "volume", "Volume, clicks and vibration"},
	{"about", "About", "info", "Name, connections and version"},
}

func opts(pairs ...string) (out []Option) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, Option{pairs[i], pairs[i+1]})
	}
	return out
}

var savers = opts("photos", "Photos", "clock", "Clock", "aurora", "Aurora", "stars", "Stars")

// List is every setting.
var List = []Def{
	{Key: "saver.on", Group: "screensaver", Name: "Screensaver", Kind: Switch, Default: true, HA: true, Needs: "screen"},
	{Key: "saver.kind", Group: "screensaver", Name: "Show", Kind: Choice, Default: "photos", HA: true, When: "saver.on=true",
		Options: append(append([]Option{}, savers...), Option{"mix", "A mix"}, Option{"dark", "Nothing (screen off)"})},
	{Key: "saver.mix", Group: "screensaver", Name: "In the mix", Kind: Many, Default: "photos,aurora,stars", Options: savers, When: "saver.kind=mix"},
	{Key: "saver.mix_every", Group: "screensaver", Name: "Change every", Kind: Range, Default: 10., Min: 1, Max: 60, Step: 1, Unit: "min", When: "saver.kind=mix"},
	{Key: "saver.after", Group: "screensaver", Name: "Start after", Kind: Range, Default: 5., Min: 1, Max: 60, Step: 1, Unit: "min", HA: true, When: "saver.on=true"},
	{Key: "saver.bright", Group: "screensaver", Name: "Brightness", Help: "Compared to normal", Kind: Range, Default: 70., Min: 5, Max: 100, Step: 5, Unit: "%", When: "saver.on=true"},
	{Key: "saver.info", Group: "screensaver", Name: "Time and weather on top", Kind: Choice, Default: "corner", When: "saver.on=true",
		Options: opts("none", "Hide", "time", "Time only", "corner", "Time and weather")},
	{Key: "saver.info_at", Group: "screensaver", Name: "Where", Kind: Choice, Default: "left", When: "saver.info=time|corner",
		Options: opts("left", "Bottom left", "right", "Bottom right", "roam", "Moves around")},
	{Key: "photos.every", Group: "screensaver", Name: "New photo every", Kind: Range, Default: 20., Min: 5, Max: 300, Step: 5, Unit: "s", HA: true, When: "saver.kind=photos|mix"},
	{Key: "photos.order", Group: "screensaver", Name: "Photo order", Kind: Choice, Default: "shuffle", When: "saver.kind=photos|mix",
		Options: opts("shuffle", "Shuffled", "name", "In order")},
	{Key: "photos.fit", Group: "screensaver", Name: "Photo size", Kind: Choice, Default: "smart", When: "saver.kind=photos|mix",
		Options: opts("smart", "Smart", "fill", "Fill the screen", "whole", "Whole photo")},
	{Key: "photos.change", Group: "screensaver", Name: "Photo change", Kind: Choice, Default: "fade", When: "saver.kind=photos|mix",
		Options: opts("fade", "Fade", "slide", "Slide", "none", "Cut")},
	{Key: "photos.move", Group: "screensaver", Name: "Slow movement", Kind: Switch, Default: false, When: "saver.kind=photos|mix"},
	{Key: "photos.from", Group: "screensaver", Name: "Photo folder", Help: "A folder in Home Assistant's media", Kind: Text, Default: "photos", When: "saver.kind=photos|mix"},
	{Key: "clock.saver", Group: "screensaver", Name: "Clock face", Kind: Choice, Default: "big",
		Options: opts("big", "Big numbers", "dial", "Dial", "words", "In words")},
	{Key: "night.saver", Group: "screensaver", Name: "At night show", Kind: Choice, Default: "clock", When: "saver.on=true",
		Options: append([]Option{{"same", "The same"}}, append(append([]Option{}, savers...), Option{"dark", "Nothing (screen off)"})...)},
	{Key: "saver.off_after", Group: "screensaver", Name: "Screen off after", Help: "0 keeps it on", Kind: Range, Default: 0., Min: 0, Max: 240, Step: 10, Unit: "min", When: "saver.on=true"},

	{Key: "bright.auto", Group: "display", Name: "Follow the room's light", Kind: Switch, Default: true, HA: true, Needs: "light"},
	{Key: "bright.level", Group: "display", Name: "Brightness", Kind: Range, Default: 80., Min: 5, Max: 100, Step: 5, Unit: "%", HA: true, Needs: "screen"},
	{Key: "bright.least", Group: "display", Name: "Never darker than", Kind: Range, Default: 8., Min: 1, Max: 50, Step: 1, Unit: "%", When: "bright.auto=true", Needs: "light"},
	{Key: "look.color", Group: "display", Name: "Colors", Kind: Choice, Default: "green", HA: true, Needs: "screen",
		Options: opts("green", "Green", "blue", "Blue", "amber", "Amber", "violet", "Violet", "light", "Light")},
	{Key: "look.turn", Group: "display", Name: "Which way up", Kind: Choice, Default: "auto", Needs: "screen",
		Options: opts("auto", "Automatic", "0", "Upright", "90", "On its side", "180", "Upside down", "270", "On its other side")},
	{Key: "night.on", Group: "display", Name: "Night mode", Kind: Switch, Default: true, HA: true, Needs: "screen"},
	{Key: "night.from", Group: "display", Name: "Night starts", Kind: Time, Default: 22. * 60, When: "night.on=true"},
	{Key: "night.to", Group: "display", Name: "Night ends", Kind: Time, Default: 7. * 60, When: "night.on=true"},
	{Key: "night.bright", Group: "display", Name: "Night brightness", Kind: Range, Default: 12., Min: 1, Max: 100, Step: 1, Unit: "%", When: "night.on=true"},
	{Key: "night.red", Group: "display", Name: "Warm colors at night", Kind: Switch, Default: true, When: "night.on=true"},

	{Key: "clock.face", Group: "home", Name: "Clock face", Kind: Choice, Default: "big", HA: true, Needs: "screen",
		Options: opts("big", "Big numbers", "dial", "Dial", "words", "In words")},
	{Key: "clock.24", Group: "home", Name: "24-hour clock", Kind: Switch, Default: false},
	{Key: "weather.on", Group: "home", Name: "Weather", Kind: Switch, Default: true, Needs: "screen"},
	{Key: "weather.of", Group: "home", Name: "Weather from", Help: "A weather entity in Home Assistant", Kind: Text, Default: "weather.forecast_home", When: "weather.on=true"},
	{Key: "home.page", Group: "home", Name: "Go back to", Kind: Choice, Default: "clock", Needs: "screen",
		Options: opts("clock", "The clock", "room", "The room's first page", "stay", "Wherever it was")},
	{Key: "home.after", Group: "home", Name: "Go back after", Kind: Range, Default: 3., Min: 1, Max: 30, Step: 1, Unit: "min", When: "home.page=clock|room"},
	{Key: "cast.at", Group: "home", Name: "Room pages from", Help: "Where BRUH Cast is: address:port", Kind: Text, Default: "", Needs: "screen"},

	{Key: "gesture.top", Group: "gestures", Name: "Swipe down from the top", Kind: Choice, Default: "panel", Acts: true, Needs: "screen"},
	{Key: "gesture.bottom", Group: "gestures", Name: "Swipe up from the bottom", Kind: Choice, Default: "home", Acts: true, Needs: "screen"},
	{Key: "gesture.two", Group: "gestures", Name: "Slide two fingers up or down", Kind: Choice, Default: "bright", Needs: "screen",
		Options: opts("nothing", "Nothing", "bright", "Brightness", "volume", "Volume")},
	{Key: "gesture.double", Group: "gestures", Name: "Tap twice", Kind: Choice, Default: "saver", Acts: true, Needs: "screen"},
	{Key: "gesture.hold", Group: "gestures", Name: "Touch and hold", Kind: Choice, Default: "talk", Acts: true, Needs: "screen"},
	{Key: "gesture.pages", Group: "gestures", Name: "Swipe between pages", Kind: Switch, Default: true, Needs: "screen"},

	{Key: "motion.lift", Group: "buttons", Name: "When picked up", Kind: Choice, Default: "nothing", Acts: true, Needs: "motion"},
	{Key: "motion.down", Group: "buttons", Name: "When laid on its face", Kind: Choice, Default: "nothing", Acts: true, Needs: "motion"},

	{Key: "lights.on", Group: "lights", Name: "Lights", Help: "A closed microphone and an alarm always show", Kind: Switch, Default: true, HA: true, Needs: "ring"},
	{Key: "lights.bright", Group: "lights", Name: "Brightness", Kind: Range, Default: 70., Min: 10, Max: 100, Step: 5, Unit: "%", HA: true, Needs: "ring", When: "lights.on=true"},
	{Key: "lights.color", Group: "lights", Name: "Color", Kind: Choice, Default: "green", Needs: "ring", When: "lights.on=true",
		Options: opts("green", "Green", "blue", "Blue", "amber", "Amber", "violet", "Violet", "white", "White")},

	{Key: "voice.mute", Group: "voice", Name: "Microphone off", Kind: Switch, Default: false, HA: true, Needs: "mic"},
	{Key: "voice.word", Group: "voice", Name: "Wake word", Kind: Choice, Default: "okay_nabu", Needs: "mic"},
	{Key: "voice.word2", Group: "voice", Name: "Second wake word", Kind: Choice, Default: "", Needs: "mic"},
	{Key: "voice.sense", Group: "voice", Name: "How easily it wakes", Kind: Choice, Default: "normal", HA: true, Needs: "mic",
		Options: opts("low", "Less easily", "normal", "Normal", "high", "More easily")},
	{Key: "voice.sound", Group: "voice", Name: "Sound when it hears you", Kind: Switch, Default: true, HA: true, Needs: "mic"},
	{Key: "voice.follow", Group: "voice", Name: "Keep listening after a question", Kind: Switch, Default: true, Needs: "mic"},
	{Key: "voice.words", Group: "voice", Name: "Show what was said", Kind: Switch, Default: true, Needs: "mic"},
	{Key: "voice.stay", Group: "voice", Name: "Replies stay for", Kind: Range, Default: 5., Min: 1, Max: 30, Step: 1, Unit: "s", When: "voice.words=true"},

	{Key: "sound.level", Group: "sound", Name: "Volume", Kind: Range, Default: 60., Min: 0, Max: 100, Step: 5, Unit: "%", Needs: "speaker"},
	{Key: "sound.click", Group: "sound", Name: "Touch sounds", Kind: Switch, Default: true, Needs: "speaker"},
	{Key: "sound.buzz", Group: "sound", Name: "Touch vibration", Kind: Choice, Default: "medium", Needs: "buzzer",
		Options: opts("off", "Off", "light", "Light", "medium", "Medium", "strong", "Strong")},
	{Key: "sound.ring", Group: "sound", Name: "Alarm volume", Kind: Range, Default: 50., Min: 5, Max: 100, Step: 5, Unit: "%", HA: true, Needs: "speaker"},
	{Key: "sound.duck", Group: "sound", Name: "Music while talking", Kind: Range, Default: 15., Min: 0, Max: 100, Step: 5, Unit: "%", Needs: "speaker"},

	{Key: "device.name", Group: "about", Name: "Name", Kind: Text, Default: "OpenIgor"},
	{Key: "device.room", Group: "about", Name: "Room", Kind: Text, Default: ""},
}
