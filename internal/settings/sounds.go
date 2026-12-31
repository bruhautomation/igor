package settings

import (
	"regexp"
	"slices"
	"strings"
)

// What a setting's options are, when they are sounds: Def.Sound. The page plays them, and the owner's own are
// offered beside them.
const (
	Press   = "press"   // a key going down
	Release = "release" // and coming up
	Tone    = "tone"    // a short sound
	Loop    = "loop"    // one that goes on until somebody stops it
)

var none = opts("none", "No sound")

// taps are the keys and buttons a touch can sound like. Every one was recorded, going down and coming up.
var taps = opts("clicky", "Clicky", "tactile", "Tactile", "thock", "Thock", "cream", "Creamy", "smooth", "Smooth",
	"spring", "Buckling spring", "typewriter", "Typewriter", "laptop", "Laptop", "button", "Push button", "switch", "Toggle switch")

var chimes = opts("wake", "Wake", "note", "Warm note", "pair", "Warm double", "rising", "Rising", "triple", "Three steps",
	"open", "Up", "close", "Down", "low", "Low", "on", "Switch on", "off", "Switch off",
	"hear", "Soft up", "got", "Soft down", "sorry", "Soft low", "hello", "Soft hello",
	"pop", "Pop", "marimba", "Marimba", "glass", "Glass", "celesta", "Celesta", "sparkle", "Sparkle", "cabin", "Cabin chime", "doorbell", "Doorbell",
	"ariel", "Ariel", "carme", "Carme", "europa", "Europa", "io", "Io", "rhea", "Rhea", "tethys", "Tethys", "salacia", "Salacia", "titan", "Titan")

var rings = opts("bell", "Bell", "ring", "Soft bells", "call", "Soft call", "beeps", "Beeps", "drip", "Drip", "nudge", "Nudge", "rise", "Rise",
	"carbon", "Carbon", "krypton", "Krypton", "osmium", "Osmium", "oxygen", "Oxygen",
	"luna", "Luna", "phobos", "Phobos", "ganymede", "Ganymede", "umbriel", "Umbriel", "atria", "Atria")

func some(all ...[]Option) []Option { return slices.Concat(all...) }

var ownSound = regexp.MustCompile(`^own-[0-9a-f]{10}$`)

// OwnSound says whether that is the name of a sound the owner brought.
func OwnSound(id string) bool { return ownSound.MatchString(id) }

// OfferSounds adds the owner's own sounds to every choice of sounds. What was one that is gone goes back to
// how it began.
func (s *Store) OfferSounds(own []Option) {
	var gone []string
	s.mu.Lock()
	for i := range s.defs {
		d := &s.defs[i]
		if d.Sound == "" {
			continue
		}
		d.Options = append(slices.DeleteFunc(slices.Clone(d.Options), func(o Option) bool { return OwnSound(o.Value) }), own...)
		if v, _ := s.is[d.Key].(string); OwnSound(v) && !slices.ContainsFunc(own, func(o Option) bool { return o.Value == v }) {
			gone = append(gone, d.Key)
		}
	}
	s.mu.Unlock()
	for _, k := range gone {
		_ = s.Set(k, s.Default(k))
	}
}

// Moments are the settings for the sounds a device makes by itself.
func (s *Store) Moments() (out []Def) {
	return slices.DeleteFunc(s.Defs(), func(d Def) bool { return d.Sound != Tone && d.Sound != Loop || !strings.HasPrefix(d.Key, "sound.") })
}

// Kind is which kind of sounds a setting chooses from; "" for every other setting.
func (s *Store) Kind(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		return d.Sound
	}
	return ""
}
