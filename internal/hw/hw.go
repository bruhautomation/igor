// Package hw is Igor's hardware contract: the fixed list of things a device can offer. The rest of
// the program sees only this. It asks what is there and adapts, and never learns which device it is on.
//
// Anything a device lacks is nil. Drivers live in packages below this one and are chosen by the
// device's profile.
package hw

import (
	"context"
	"image"
	"io"
	"math"
	"net"
	"time"
)

// Version is the contract's. It goes up when something here changes for drivers.
const Version = 1

// Device is everything one device offers. A nil field is hardware that is not there.
type Device struct {
	ID    string // the profile's folder name
	Maker string
	Model string
	Short string // what people call it, for the name it has until somebody gives it one

	Screen    Screen
	Edge      float64 // the screen's shorter side in inches, where that is known
	Stands    string  // the way the picture goes when nothing measures it, one of Ways
	Backlight Backlight
	Touch     <-chan Touch
	Keys      <-chan Key
	Buttons   []string // the names Keys can have
	Speaker   Speaker
	Mic       Mic
	Motion    Motion
	Light     Light
	Power     Power
	Buzzer    Buzzer
	Ring      Ring
	Shutter   Shutter
	Host      Host // the system that stays on the device, where this program is only a guest
	Camera    Camera
	Behind    Camera // a second one, on the back
	Bluetooth *Radio
	// Video has the system decode a stream: its pictures come one after the other, each of w by h pixels of
	// four bytes, until the line is closed.
	Video  func(ctx context.Context, url string, w, h int) (net.Conn, error)
	Jack   func() bool                   // whether something is plugged into the headphone jack
	Signal func() (dbm float64, ok bool) // how well the Wi-Fi is heard, where the kernel does not say
	Others func() []Sense                // what else it measures
	Near   func() (float64, bool)        // higher the closer something is to the screen
	Boost  func(why string, on bool)     // the processor at full speed for as long as there is a reason
}

// Turn is how far the picture is turned clockwise on the panel: 0, 90, 180 or 270.
type Turn int

// Ways are how a picture can stand: Way and TurnTo say which turn that is on a panel of a size.
var ways = []string{"portrait", "landscape", "portrait-flipped", "landscape-flipped"}

// Way is how the picture stands on a panel of that size when it is turned so far.
func (t Turn) Way(w, h int) string {
	i := int(t) / 90
	if w > h { // it lies by itself, so a quarter turn stands it up
		i = []int{1, 0, 3, 2}[i%4]
	}
	return ways[i%4]
}

// TurnTo is the turn that has the picture stand in a way; ok is false when there is no such way.
func TurnTo(way string, w, h int) (t Turn, ok bool) {
	for t = 0; t < 360; t += 90 {
		if t.Way(w, h) == way {
			return t, true
		}
	}
	return 0, false
}

// Screen is a panel. It shows whole frames only, so what is drawn is always the newest.
type Screen interface {
	// Size is the panel's own, before any turning.
	Size() (w, h int)
	// Show puts the changed rectangles of an upright canvas on the glass, turned. Call it only after
	// Ready said so.
	Show(canvas *image.RGBA, changed []image.Rectangle, turn Turn) error
	// Ready gets a value when the next frame may be shown.
	Ready() <-chan bool
	// Power lights the panel or puts it out.
	Power(on bool) error
	Close() error
}

// Backlight is how bright the panel is, 0 to 1.
type Backlight interface{ Set(level float64) error }

// Touch is one finger, in the panel's own pixels.
type Touch struct {
	ID    int
	Phase Phase
	X, Y  int
	At    time.Time
}

// Phase is what a finger did.
type Phase uint8

const (
	Down Phase = iota
	Move
	Up
	Lost // the system took the finger for something of its own: it is up, and meant nothing
)

// Key is a button on the device.
type Key struct {
	Name string // power, volume-up, volume-down, mute, action, or whatever the device's folder calls it
	Down bool
	At   time.Time
}

// Speaker takes sound as 48 kHz stereo, 20 ms at a time, and keeps the pace: Write returns when the
// device wants the next piece.
type Speaker interface {
	// Write plays one piece and says when its first sample will be heard.
	Write(frames []int16) (heard time.Time, err error)
	// Volume is 0 to 1; 0 is silent.
	Volume(v float64) error
	Close() error
}

// Constant is a Speaker that wants silence too while nothing plays, because its amplifier takes too long to begin.
type Constant interface {
	Constant() bool
	Late() int // how often sound came too late for it, since the start
}

// Rate and Piece are the speaker's: samples a second, and the samples per channel in one Write.
const (
	Rate  = 48000
	Piece = Rate / 50
)

// Mic gives sound as 16 kHz mono.
type Mic interface {
	// Read fills b and says when its last sample was heard.
	Read(b []int16) (heard time.Time, err error)
	Close() error
}

// Array is a Mic made of several. What Read gives is their average.
type Array interface {
	Mic
	Count() int
	// Each is what every one of them heard of what Read gave last, from -32768 to 32767, and not cut off there. It is
	// good until the next Read.
	Each() [][]float32
}

// MicRate is the microphone's samples a second.
const MicRate = 16000

// Motion says which way up the device is held.
type Motion interface {
	// Held is the turn that puts the picture upright, or ok false when there is no clear answer.
	Held() (t Turn, ok bool)
	// Facing is how much the screen looks up: 1 flat on its back, 0 upright, -1 on its face.
	Facing() (up float64, ok bool)
}

// Light is how bright the room is.
type Light interface{ Lux() (float64, error) }

// Sense is one thing a device measures, for somebody to read.
type Sense struct {
	ID    string  `json:"id"` // light, motion, battery, sound, wifi, mute, or heat and the like with a name of its own
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
	Say   string  `json:"say"`            // the reading in words
	More  string  `json:"more,omitempty"` // what else there is to say
}

// Battery is what a device with one can say.
type Battery struct {
	Volts    float64
	Percent  int // -1 when it cannot be told
	Celsius  float64
	Plugged  bool
	Charging bool
	Care     string // "held" while charging is paused as asked, "hot", "cold" or "fault" while it is not safe
}

// Power is the battery, where there is one.
type Power interface{ Battery() (Battery, error) }

// Keeper is a Power that can pause charging. What it is asked for holds only for some minutes, so that a
// battery is charged when nobody looks after it any more. It never makes a battery charge that must not.
type Keeper interface {
	Hold(pause bool) error
	// Rests is whether the cable runs the device while charging is paused. Where it does not, pausing at a
	// level would have the battery go up and down all day, which wears it faster than being full.
	Rests() bool
}

// Camera takes pictures. It is on only while somebody asks for them, and a few seconds longer.
type Camera interface {
	Picture(ctx context.Context) (*image.RGBA, error)
	On() bool
	// Stop turns it off at once.
	Stop()
}

// Upright is a Camera whose pictures stand still while the device is turned.
type Upright interface {
	// Upright is how far its pictures have to be turned to the right while the screen is held so.
	Upright(held Turn) Turn
}

// Buzzer shakes the device.
type Buzzer interface{ Buzz(d time.Duration) }

// Shutter cuts the microphones off outside this program's reach, as a mute button wired to them does.
type Shutter interface {
	Muted() (bool, error)
	// Mute may give errors.ErrUnsupported: some let only the button do one or the other.
	Mute(on bool) error
}

// Host is a system that goes on running the device, as Android does under the app. It keeps to itself what
// this program does elsewhere: when it starts, what is in front, how the battery is charged.
type Host interface {
	// Ask passes on one of the settings that are its business, those beginning with "app.".
	Ask(key string, value any) error
	// Facts are what it has to say, for people: a name and a value each.
	Facts() [][2]string
	// Gone is closed when what this program is a guest of has ended.
	Gone() <-chan struct{}
	// Close lets go of it, and of all the hardware it does.
	Close() error
}

// Lies is which edge points up, when one clearly does: tilted more than 30 degrees from flat, and not
// near a corner. right and top are what pulls to the panel's right and to its top, in g.
func Lies(right, top float64) (Turn, bool) {
	x, y := math.Abs(right), math.Abs(top)
	if hi, lo := max(x, y), min(x, y); hi < .5 || lo*7 > hi*4 {
		return 0, false
	}
	switch {
	case y > x && top > 0:
		return 0, true
	case y > x:
		return 180, true
	case right > 0:
		return 90, true
	}
	return 270, true
}

// Ring is a device's lights: a ring, a bar or a single one. The first is the one at the front, and
// they run clockwise seen from above.
type Ring interface {
	Count() int
	// Set shows one color for each light.
	Set(colors [][3]uint8) error
}

// Radio is Bluetooth.
type Radio struct {
	Open    func() (io.ReadWriteCloser, error) // the line to it: whole packets, both ways
	Address string                             // the unit's own, when the radio does not know it by itself
}
