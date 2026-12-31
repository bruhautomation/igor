package start

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var green = [3]uint8{14, 240, 120}

func sum(f [][3]uint8) (n int) {
	for _, c := range f {
		n += int(c[1])
	}
	return n
}

func TestFrame(t *testing.T) {
	was, _ := Frame(green, .7, 0, -1, 12)
	most := 0
	for s := 0.; s < 60; s += Every.Seconds() {
		f, over := Frame(green, .7, s, -1, 12)
		if over {
			t.Fatalf("over after %.1f s, and nothing was ready", s)
		}
		for i := range f {
			if f[i] != f[(12-i)%12] {
				t.Fatalf("at %.1f s the two sides differ: %v", s, f)
			}
			if d := int(f[i][1]) - int(was[i][1]); d > 60 || d < -30 { // a beat comes quickly, and goes gently
				t.Fatalf("at %.2f s light %d jumps by %d", s, i, d)
			}
			most = max(most, int(f[i][1]))
		}
		if s > 1 && f[0] == ([3]uint8{}) {
			t.Fatalf("the front is dark at %.2f s", s)
		}
		was = f
	}
	if limit := 87; most > limit || most < 60 {
		t.Errorf("its brightest is %d", most)
	}
	lit := func(from float64) (back int) { // the most the back gets in one beat
		for s := from; s < from+every; s += .02 {
			f, _ := Frame(green, .7, s, -1, 12)
			back = max(back, int(f[6][1]))
		}
		return
	}
	if early, late := lit(3), lit(40); early != 0 || late < 15 {
		t.Errorf("the back is %d at first and %d later", early, late)
	}
	if f, _ := Frame(green, 0, 10, meet, 12); sum(f) != 0 {
		t.Errorf("with the lights turned off it shows %v", f)
	}
}

func TestEnd(t *testing.T) {
	for _, n := range []int{1, 2, 12, 24} {
		a, _ := Frame(green, .5, 20, -1, n)
		b, _ := Frame(green, .5, 20, 0, n)
		for i := range a {
			if a[i] != b[i] {
				t.Errorf("%d lights: the end begins with a jump", n)
			}
		}
		top, _ := Frame(green, .5, 20.4, full, n)
		out, over := Frame(green, .5, 23, Ends-.01, n)
		if sum(top) < 55*n || sum(out) > n || over {
			t.Errorf("%d lights: %d at the top and %d at the end, over: %v", n, sum(top), sum(out), over)
		}
		if f, over := Frame(green, .5, 24, Ends, n); !over || sum(f) != 0 {
			t.Errorf("%d lights: it does not end", n)
		}
	}
	// On the first note the front has the light, on the second the back.
	if f, _ := Frame(green, .7, 20, leave+.05, 12); f[0][1] <= f[6][1] {
		t.Errorf("they set out from %v", f)
	}
	if f, _ := Frame(green, .7, 20, meet+.03, 12); f[6][1] <= f[0][1] || f[6][0] <= green[0] {
		t.Errorf("they meet at %v", f)
	}
	if f, over := Frame(green, .5, 1, -1, 0); len(f) != 0 || over {
		t.Error("no lights at all")
	}
}

func TestOn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "uptime")
	if _, ok := on(p); ok {
		t.Error("without the file it knows")
	}
	_ = os.WriteFile(p, []byte("12.50 40.00\n"), 0o600)
	if at, ok := on(p); !ok || time.Since(at) < 12500*time.Millisecond || time.Since(at) > 13*time.Second {
		t.Errorf("%v ago", time.Since(at))
	}
	_ = os.WriteFile(p, []byte("soon"), 0o600)
	if _, ok := on(p); ok {
		t.Error("it believes anything")
	}
}
