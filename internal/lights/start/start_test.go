package start

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var green = [3]uint8{40, 255, 150}

func sum(f [][3]uint8) (n int) {
	for _, c := range f {
		n += int(c[1])
	}
	return n
}

func TestFrame(t *testing.T) {
	was, _ := Frame(green, .7, 2, -1, 12)
	most := 0
	for s := 2.; s < 60; s += Every.Seconds() {
		f, over := Frame(green, .7, s, -1, 12)
		if over {
			t.Fatalf("over after %.1f s, and nothing was ready", s)
		}
		for i := range f {
			if f[i] != f[(12-i)%12] {
				t.Fatalf("at %.1f s the two sides differ: %v", s, f)
			}
			if d := int(f[i][1]) - int(was[i][1]); d > 30 || d < -30 {
				t.Fatalf("at %.2f s light %d jumps by %d", s, i, d)
			}
			most = max(most, int(f[i][1]))
		}
		was = f
	}
	if limit := 92; most > limit || most < 60 {
		t.Errorf("its brightest is %d", most)
	}
	early, _ := Frame(green, .7, 3, -1, 12)
	late, _ := Frame(green, .7, 40, -1, 12)
	if early[6] != ([3]uint8{}) || late[6] == ([3]uint8{}) {
		t.Errorf("the back is %v at first and %v later", early[6], late[6])
	}
	if f, _ := Frame(green, 0, 10, .3, 12); sum(f) != 0 {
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
		top, _ := Frame(green, .5, 20.4, rises, n)
		out, over := Frame(green, .5, 21.29, Ends-.01, n)
		if sum(top) != 64*n || sum(out) > n || over {
			t.Errorf("%d lights: %d at the top and %d at the end, over: %v", n, sum(top), sum(out), over)
		}
		if f, over := Frame(green, .5, 22, Ends, n); !over || sum(f) != 0 {
			t.Errorf("%d lights: it does not end", n)
		}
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
