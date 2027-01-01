package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/kin"
	"github.com/bruhautomation/igor/internal/lights"
	"github.com/bruhautomation/igor/internal/lights/start"
	"github.com/bruhautomation/igor/internal/profile"
	"github.com/bruhautomation/igor/internal/voice"
)

// A microcontroller cannot run the program the other devices run, so a few things are written twice. Here
// the firmware's are held against the program's.
func same(t *testing.T, in string) []string {
	t.Helper()
	cc, err := exec.LookPath("g++")
	if err != nil {
		t.Skip("there is no C++ compiler here")
	}
	exe := filepath.Join(t.TempDir(), "same")
	if out, err := exec.Command(cc, "-std=gnu++20", "-O1", "-Wall", "-Werror", "-o", exe, "../../base/esp/tests/same.cpp").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	c := exec.Command(exe)
	c.Stdin = strings.NewReader(in)
	b, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestRing(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	shows := []string{"steady", "breathe", "spin", "wave", "sparkle", "pulse", "flash", "gather", "voice", "rainbow", "front", "off"}
	style := func() lights.Style {
		return lights.Style{Show: shows[r.Intn(len(shows))], Color: [3]uint8{uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256))}}
	}
	var in strings.Builder
	var want [][][3]uint8
	yes := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	for range 4000 {
		s := lights.State{Phase: []voice.Phase{voice.Idle, voice.Listening, voice.Thinking, voice.Replying}[r.Intn(4)],
			Ringing: r.Intn(6) == 0, Muted: r.Intn(4) == 0, Lost: r.Intn(4) == 0, Color: style().Color,
			Bright: float64(r.Intn(21)) / 20, Dim: float64(r.Intn(21)) / 20, Speed: []float64{.5, 1, 1.7}[r.Intn(3)],
			Listen: style(), Think: style(), Reply: style(), Ring: style(), Mute: style(), Idle: style()}
		volume, at, level, n := -1., r.Float64()*30, r.Float64(), []int{1, 2, 12, 24}[r.Intn(4)]
		if r.Intn(5) == 0 {
			volume = r.Float64()
		}
		phase := map[voice.Phase]int{voice.Idle: 0, voice.Listening: 1, voice.Thinking: 2, voice.Replying: 3}[s.Phase]
		fmt.Fprintln(&in, "ring", phase, yes(s.Ringing), yes(s.Muted), yes(s.Lost), s.Bright, s.Dim, s.Speed, volume, at, level, n, s.Color[0], s.Color[1], s.Color[2])
		for _, y := range []lights.Style{s.Listen, s.Think, s.Reply, s.Ring, s.Mute, s.Idle} {
			fmt.Fprintln(&in, y.Show, y.Color[0], y.Color[1], y.Color[2])
		}
		f, _ := lights.Frame(s, volume, at, level, n)
		want = append(want, f)
	}
	got := same(t, in.String())
	if len(got) != len(want) {
		t.Fatalf("%d answers to %d questions", len(got), len(want))
	}
	for i, f := range want {
		v := strings.Fields(got[i])
		for j, c := range f {
			for k := range c {
				var x int
				_, _ = fmt.Sscan(v[3*j+k], &x)
				if math.Abs(float64(x)-float64(c[k])) > 1 {
					t.Fatalf("case %d, light %d: %d instead of %d", i, j, x, c[k])
				}
			}
		}
	}
}

// Every light of the start is the same here and there.
func TestStart(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	var in strings.Builder
	var want [][][3]uint8
	for range 4000 {
		c := [3]uint8{uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256))}
		bright, at, done, n := float64(r.Intn(21))/20, r.Float64()*30, -1., []int{1, 2, 12, 24}[r.Intn(4)]
		if r.Intn(2) == 0 {
			done = r.Float64() * start.Ends
		}
		fmt.Fprintln(&in, "start", c[0], c[1], c[2], bright, at, done, n)
		f, _ := start.Frame(c, bright, at, done, n)
		want = append(want, f)
	}
	for i, line := range same(t, in.String()) {
		v := strings.Fields(line)
		for j, c := range want[i] {
			for k := range c {
				var x int
				_, _ = fmt.Sscan(v[3*j+k], &x)
				if math.Abs(float64(x)-float64(c[k])) > 1 {
					t.Fatalf("case %d, light %d: %d instead of %d", i, j, x, c[k])
				}
			}
		}
	}
}

// The loop looks at the clock before it asks who answers, and what begins after that look is a moment ahead of
// it. Taken for 49 days, that ended every request made with the wake word.
func TestPassed(t *testing.T) {
	const most = 1<<32 - 1
	cases := []struct {
		now, since, ms uint32
		want           string
	}{
		{1000, 1001, 700, "0"}, {1000, 1000, 700, "0"}, {1000, 300, 700, "0"}, {1000, 299, 700, "1"},
		{50, most - 100, 700, "0"}, {5000, most - 100, 700, "1"}, {most, 3, 700, "0"}, {3_000_000_000, 5, 700, "1"},
	}
	var in strings.Builder
	for _, c := range cases {
		fmt.Fprintln(&in, "passed", c.now, c.since, c.ms)
	}
	for i, is := range same(t, in.String()) {
		if c := cases[i]; is != c.want {
			t.Errorf("now %d, since %d, %d ms: %s instead of %s", c.now, c.since, c.ms, is, c.want)
		}
	}
}

func TestAsked(t *testing.T) {
	k, err := kin.Open(t.TempDir(), "me", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Told(kin.House{Key: strings.Repeat("ab", 32), Peers: []kin.Peer{
		{ID: "a", Name: "Dot", Room: "Living room", Address: "127.0.0.1:1", Speaker: true},
		{ID: "b", Name: "Echo 2", Room: "Hall", Address: "127.0.0.1:2", Speaker: true}}}); err != nil {
		t.Fatal(err)
	}
	said := []string{"Call the living room.", "Call living room please", "Please call Echo two!", "Can you talk to the living?", "Open the intercom with echo 2",
		"Intercom", "Please open the intercom.", "use an intercom", "Start intercom", "Call everyone", "Buzz the whole house.", "Call the house", "call house", "Call all rooms",
		"Ring every device", "Call mom", "Turn on the living room light", "What time is it?", "Connect me to my living room", "Connect me with echo 2", "Ring", "call", "Speak to our Living Room",
		"could you open an intercom in the living room", "Open the living room blinds", "the intercom", "open the garage", "Living room’s light", "please start the intercom"}
	got := same(t, "asked "+strings.Join(said, "\nasked ")+"\n")
	for i, s := range said {
		who, is := k.Asked(s)
		v := strings.Split(got[i], "|")
		// The firmware looks the name up itself: whether one of the two has it is the last of the three.
		gotIs := v[0] == "1" && (v[1] == "" || v[1] == "everyone" || v[2] == "1")
		if gotIs != is || is && (who == "" || who == "everyone") && v[1] != who {
			t.Errorf("%q: %v instead of %q, %v", s, v, who, is)
		}
	}
}

func TestBells(t *testing.T) {
	v := strings.Fields(same(t, "bell\n")[0])
	var want []int16 // one side of the two
	for i := 0; i < len(audio.Heard); i += 2 {
		want = append(want, audio.Heard[i])
	}
	every := hw.Rate / 100
	if v[0] != fmt.Sprint(16000*len(want)/hw.Rate) {
		t.Fatalf("%s samples of %d", v[0], len(want))
	}
	for i, s := range v[1:] {
		var x int
		_, _ = fmt.Sscan(s, &x)
		if math.Abs(float64(x)-float64(want[i*every])) > 300 {
			t.Errorf("at %d ms: %d instead of %d", 10*i, x, want[i*every])
		}
	}
}

// What is packed here comes out there, close to what it was.
func TestTunes(t *testing.T) {
	b, err := sounds()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d KB for all themes", len(b)>>10)
	file := filepath.Join(t.TempDir(), "sounds.bin")
	if err := os.WriteFile(file, b, 0o644); err != nil {
		t.Fatal(err)
	}
	shelf := audio.Shelf("")
	var in strings.Builder
	for _, name := range names() {
		fmt.Fprintln(&in, "tune", file, name)
	}
	all := same(t, in.String())
	for _, name := range names() {
		want := slower(shelf.Sound(name))
		got := strings.Fields(all[0])
		all = all[1:]
		if len(got) != len(want) {
			t.Fatalf("%s: %d samples of %d", name, len(got), len(want))
		}
		is, off := 0., 0.
		for i, w := range want {
			var x int
			_, _ = fmt.Sscan(got[i], &x)
			is, off = is+float64(w)*float64(w), off+math.Pow(float64(x)-float64(w), 2)
		}
		if db := 10 * math.Log10(is/off); db < 18 {
			t.Errorf("%s: only %.0f dB between the sound and what is wrong with it", name, db)
		}
	}
}

// Every setting of such a device is one the firmware follows, or is said to be left out.
func TestDefs(t *testing.T) {
	f, err := profile.Read("../../devices/nabucasa-voice-pe")
	if err != nil {
		t.Fatal(err)
	}
	defs, err := Defs(f)
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, d := range defs {
		has[d.Key] = true
	}
	for _, k := range []string{"voice.mute", "voice.word", "intercom.to", "sound.ring", "lights.idle", "button.action.press", "sound.theme", "sound.start", "sound.step", "sound.mute", "sound.timer"} {
		if !has[k] {
			t.Errorf("%s is missing", k)
		}
	}
	for _, k := range append([]string{"screen.bright", "saver.on", "sound.tap", "sound.announce"}, left...) {
		if has[k] {
			t.Errorf("%s is not for this device", k)
		}
	}
	if len(entities(defs)["light"]) != 1 {
		t.Error("the ring is no light of Home Assistant's")
	}
}

// "Stop" ends a call when it is quiet after it, and not when the sentence goes on. voice.TestHang is the same for the other devices.
func TestAlone(t *testing.T) {
	var in strings.Builder
	want := []string{"1", "0", "0"}
	for _, c := range [][3]float64{{60, 3000, 70}, {60, 3000, 1500}, {60, 60, 60}} { // the room, the word, what comes after it
		in.WriteString("alone 160")
		for i := range 160 {
			switch {
			case i < 115:
				fmt.Fprint(&in, " ", c[0])
			case i < 140:
				fmt.Fprint(&in, " ", c[1])
			default:
				fmt.Fprint(&in, " ", c[2])
			}
		}
		in.WriteString("\n")
	}
	if got := same(t, in.String()); strings.Join(got, "") != strings.Join(want, "") {
		t.Errorf("%v instead of %v", got, want)
	}
}
