// Package hw is OpenIgor's hardware contract: the fixed list of things a device can offer. The rest of
// the program sees only this. It asks what is there and adapts, and never learns which device it is on.
//
// Anything a device lacks is nil. Drivers live in packages below this one and are chosen by the
// device's profile.
package hw

import (
	"image"
	"time"
)

// Version is the contract's. It goes up when something here changes for drivers.
const Version = 1

// Device is everything one device offers. A nil field is hardware that is not there.
type Device struct {
	ID    string // the profile's folder name
	Maker string
	Model string

	Screen    Screen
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
	Boost     func(why string, on bool) // the processor at full speed for as long as there is a reason
}

// Turn is how far the picture is turned clockwise on the panel: 0, 90, 180 or 270.
type Turn int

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

// Buzzer shakes the device.
type Buzzer interface{ Buzz(d time.Duration) }

// Shutter cuts the microphones off outside this program's reach, as a mute button wired to them does.
type Shutter interface {
	Muted() (bool, error)
	// Mute may give errors.ErrUnsupported: some let only the button do one or the other.
	Mute(on bool) error
}

// Ring is a device's lights: a ring, a bar or a single one. The first is the one at the front, and
// they run clockwise seen from above.
type Ring interface {
	Count() int
	// Set shows one color for each light.
	Set(colors [][3]uint8) error
}
