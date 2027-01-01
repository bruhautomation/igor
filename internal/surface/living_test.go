package surface

import (
	"image/color"
	"strings"
	"testing"
	"time"
)

func built(t *testing.T, w, h int, r Room) (*Surface, *float64) {
	t.Helper()
	s, now := New(w, h), new(float64)
	s.seconds = func() float64 { return *now }
	s.SetRoom(r)
	for i := 0; i < 12000 && s.Building(); i++ {
		s.Step()
		time.Sleep(5 * time.Millisecond)
	}
	*now++
	s.Step()
	return s, now
}

// What plays: its keys, its volume and its picture.
func TestMedia(t *testing.T) {
	t.Parallel()
	for _, z := range [][2]int{{1280, 800}, {800, 1280}} {
		s, now := built(t, z[0], z[1], Room{Things: []Item{{ID: "media_player.a", Name: "A", Kind: "volume", Steps: 20}},
			Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "media", Name: "Speaker", Of: []string{"media_player.a"}, At: [4]Num{num(100), num(100), num(900), num(300)}}}}}})
		var sent []Command
		s.Send = func(c Command) { sent = append(sent, c) }
		p := s.look.parts[0].(*media)
		tap := func(b box) {
			x, y := b.mid()
			s.Down(1, int(x), int(y))
			s.Up(1, false)
			*now++
			s.Step()
		}
		tap(p.keys[1])
		if len(sent) != 1 || sent[0].ID != "play_pause|media_player.a" || !sent[0].Press {
			t.Errorf("play sent %+v", sent)
		}
		tap(p.keys[2])
		if len(sent) != 1 {
			t.Error("there is no next one, and it was asked for")
		}
		if s.Watching() != nil {
			t.Error("there is no picture to ask for")
		}
		s.SetState("media_player.a", State{V: 40, M: &Media{Title: "Song", Is: "playing", Next: true, Art: "x"}})
		s.Step()
		tap(p.keys[2])
		if len(sent) != 2 || sent[1].ID != "next|media_player.a" {
			t.Errorf("next sent %+v", sent)
		}
		size := s.Watching()["media_player.a"]
		if size[0] < 60 || size[0] != size[1] || size[2] != 0 {
			t.Errorf("the picture is wanted as %v", size)
		}
		green := color.RGBA{0, 200, 0, 255}
		s.SetFrame("media_player.a", false, plain(size[0], size[1], green))
		x, y := p.art.mid()
		if s.Step(); s.Canvas.RGBAAt(int(x), int(y)) != green {
			t.Error("the picture is not there")
		}
		s.SetState("media_player.a", State{V: 40, M: &Media{Title: "Another", Is: "playing", Art: "y"}})
		if s.Step(); s.Canvas.RGBAAt(int(x), int(y)) == green {
			t.Error("another song has the picture of the last")
		}
		// The volume goes as far as the finger does, in its steps.
		x, y = p.bar.x+p.bar.w*.4, p.bar.y+p.bar.h/2
		s.Down(1, int(x), int(y))
		s.Move(1, int(x+p.bar.w*.25), int(y))
		if held, moves := s.Held(1); !held || !moves {
			t.Error("the page would turn under the finger")
		}
		*now++
		s.Step()
		s.Up(1, false)
		if c := sent[len(sent)-1]; c.V == nil || *c.V != 70 && *c.V != 60 {
			t.Errorf("the volume is %+v", c)
		}
		n := len(sent)
		s.SetState("media_player.a", State{Gone: true})
		*now += 10
		s.Step()
		tap(p.keys[1])
		tap(p.bar)
		if len(sent) != n {
			t.Errorf("it is gone, and still: %+v", sent[n:])
		}
	}
}

// The weather and a calendar are drawn in any place, with anything in them.
func TestLivingParts(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 40)
	icons := map[string]string{"sunny": "M2 2H22V22H2Z"}
	c := Chart{Now: &Sky{T: -12, Icon: "sunny", Says: long}, Days: []Day{{long, 40, 60, "sunny"}, {"Mon", 40, 40, "none"}, {"Tue", -140, -160, ""}}}
	for i := range 30 {
		c.Events = append(c.Events, Event{Day: long[:5*(i/4+1)], Time: long, Name: long, Of: i % 4, Now: i%2 == 0})
	}
	for _, z := range [][2]int{{1280, 800}, {800, 1280}, {480, 320}} {
		var parts []Elem
		for i, at := range [][4]float64{{0, 0, 260, 170}, {300, 0, 900, 170}, {0, 200, 260, 560}, {300, 200, 900, 560}} {
			a := [4]Num{num(at[0]), num(at[1]), num(at[2]), num(at[3])}
			parts = append(parts, Elem{Kind: []string{"weather", "calendar"}[i%2], At: a, Cols: 7, Icons: icons, List: []Row{{K: "a", Name: "Name"}, {K: "calendar.x", Color: "#ff0000"}}},
				Elem{Kind: []string{"calendar", "weather"}[i%2], At: a, Cols: i, List: []Row{{K: "a"}}}, Elem{Kind: "media", At: a, Of: []string{"media_player.no"}}, Elem{Kind: "weather", At: a})
		}
		s, now := built(t, z[0], z[1], Room{Pages: []Page{{Name: "One", Parts: parts}}})
		for _, is := range []Chart{{}, c, {Now: c.Now}, {Days: c.Days, Events: c.Events[:1]}} {
			s.SetChart("a", is)
			*now++
			if d, _ := s.Step(); len(d) == 0 {
				t.Errorf("%v: nothing was drawn of %+v", z, is)
			}
		}
	}
}
