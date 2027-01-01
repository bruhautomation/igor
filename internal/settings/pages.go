package settings

import "strings"

// Page is one of the settings' pages. Most have more than one part, so that there are few enough to see at once.
type Page struct {
	ID, Name, Icon, Line string
	Parts                []Section
}

// Section is a piece of a page with a heading; the first one of a page may do without.
type Section struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Pages are all of them, by their names.
var Pages = []Page{
	{"about", "About", "info", "Name, room and version", []Section{{"about", ""}, {"app", "This app"}}},
	{"gestures", "Buttons and gestures", "hand", "What the buttons, swipes and taps do", []Section{{"buttons", "Buttons"}, {"gestures", "One finger"}, {"two", "Two fingers"}, {"three", "Three fingers"}, {"four", "Four fingers"}, {"sliders", "Pages and sliders"}}},
	{"camera", "Camera", "camera", "The device's own camera, off until you turn it on", []Section{{"camera", ""}}},
	{"display", "Display", "sun", "Brightness, colors and rotation", []Section{{"display", ""}}},
	{"home", "Home screen", "home", "Clock, weather, calendars, and where it returns to", []Section{{"home", ""}, {"calendar", "Calendar"}}},
	{"lights", "Lights", "sun", "The ring that shows it is listening", []Section{{"lights", ""}}},
	{"night", "Night", "moon", "When it is night, and what changes then", []Section{{"night", ""}}},
	{"battery", "Power", "battery", "Restart, power off, and the battery", []Section{{"battery", ""}}},
	{"screensaver", "Screensaver", "image", "What shows when nobody is using it", []Section{{"screensaver", ""}, {"photos", "Photos"}, {"near", "Waking it without a touch"}}},
	{"sensors", "Sensors", "gauge", "What the device measures now", nil},
	{"sound", "Sound", "volume", "How loud everything is, and what you hear", []Section{{"sound", "Volume and music"}, {"sounds", "Sounds"}}},
	{"voice", "Voice and intercom", "mic", "Wake words, replies, and calls between devices", []Section{{"voice", "Voice"}, {"intercom", "Intercom"}}},
	{"wifi", "Wi-Fi and Bluetooth", "wifi", "The network it is in, and what is nearby", []Section{{"wifi", "Wi-Fi"}, {"bluetooth", "Bluetooth"}}},
}

// split are the settings that have a part of their own, away from their group, by how their keys begin.
var split = [][2]string{{"photos.", "photos"}, {"near.", "near"}, {"gesture.two", "two"}, {"gesture.three", "three"}, {"gesture.four", "four"}, {"gesture.pages", "sliders"}, {"touch.", "sliders"}}

// Section is where on its page a setting is.
func (d Def) Section() string {
	for _, s := range split {
		if strings.HasPrefix(d.Key, s[0]) {
			return s[1]
		}
	}
	return d.Group
}
