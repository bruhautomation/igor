package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/surface"
)

// What a finger asks for, how a thing is shown, and a day's history come out as they did in BRUH Cast,
// whose Python wrote testdata/doing.json.
func TestDoingAsCast(t *testing.T) {
	t.Parallel()
	var want struct {
		Things []struct {
			ID, S, Text, X string
			A              map[string]any
			State          any
			Reading        float64
			Does           [][2]json.RawMessage
		}
		Days []struct {
			T      []float64
			V      []*float64
			On     []bool
			Points []float64
			Steps  any
			Spans  any
		}
		Weather struct {
			Now           time.Time
			Hourly, Daily []outlook
			Want          any
		}
		Short [][3]string
	}
	raw, err := os.ReadFile("testdata/doing.json")
	if err == nil {
		err = json.Unmarshal(raw, &want)
	}
	if err != nil {
		t.Fatal(err)
	}
	say := func(at string, bad []string) {
		if len(bad) > 0 {
			t.Errorf("%s:\n%s", at, strings.Join(bad, "\n"))
		}
	}
	for _, w := range want.Things {
		r := &row{w.S, w.A}
		at := fmt.Sprint(w.ID, " ", w.S, " ", w.A)
		say(at, differs("state", w.State, tree(t, state(w.ID, r))))
		if reading(r) != w.Reading || says(r, "", 120) != w.Text || says(r, "x", 120) != w.X {
			t.Errorf("%s: %v %q %q, not %v %q %q", at, reading(r), says(r, "", 120), says(r, "x", 120), w.Reading, w.Text, w.X)
		}
		for _, d := range w.Does {
			var q asked
			if err := json.Unmarshal(d[0], &q); err != nil {
				t.Fatal(err)
			}
			// These two Cast let through: a lock that wants a code, and a mode for a thermostat that is away.
			if domain(w.ID) == "lock" && w.A["code_format"] != nil && q.V != nil || q.Mode != "" && domain(w.ID) == "climate" && r.away() {
				if jobs, err := doing(w.ID, q, r); err == nil {
					t.Errorf("%s %s: %v", at, d[0], jobs)
				}
				continue
			}
			jobs, err := doing(w.ID, q, r)
			have := any("no")
			if err == nil {
				list := []any{}
				for _, j := range jobs {
					if j.data == nil {
						j.data = map[string]any{}
					}
					list = append(list, []any{j.action, j.data})
				}
				have = list
			}
			say(at+" "+string(d[0]), differs("does", tree(t, []byte(d[1])), tree(t, have)))
		}
	}
	for i, d := range want.Days {
		var h, run []point
		for k, at := range d.T {
			p := point{at: at}
			if d.V[k] != nil {
				p.v, p.some = *d.V[k], true
			}
			h, run = append(h, p), append(run, point{at, 1, d.On[k]})
		}
		at := fmt.Sprint("day ", i)
		say(at, differs("points", tree(t, append([]float64{}, d.Points...)), tree(t, append([]float64{}, curve(h)...))))
		say(at, differs("steps", d.Steps, tree(t, append([][2]float64{}, steps(h)...))))
		say(at, differs("spans", d.Spans, tree(t, append([][2]float64{}, spans(run)...))))
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	var is surface.Chart
	weather(&is, want.Weather.Hourly, want.Weather.Daily, want.Weather.Now.In(loc))
	say("weather", differs("", want.Weather.Want, tree(t, map[string]any{"hour": is.Hour, "hours": is.Hours, "days": is.Days})))
	for _, s := range want.Short {
		if got := short(s[0], s[1]); got != s[2] {
			t.Errorf("%q in %q is %q, not %q", s[0], s[1], got, s[2])
		}
	}
}
