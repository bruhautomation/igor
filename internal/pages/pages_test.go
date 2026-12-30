package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// house is a pretend one.
type house struct {
	Areas  map[string]string `json:"areas"`
	Things map[string]struct {
		Area string         `json:"area"`
		S    string         `json:"s"`
		A    map[string]any `json:"a"`
	} `json:"things"`
	Icons map[string]string `json:"icons"`
}

func readHouse(t testing.TB, dir string) *house {
	t.Helper()
	h := &house{}
	raw, err := os.ReadFile(filepath.Join(dir, "house.json"))
	if err == nil {
		err = json.Unmarshal(raw, h)
	}
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *house) view() *view {
	v := &view{things: map[string]*row{}, items: map[string]item{}, areas: map[string]*area{}, at: map[string]string{}, hidden: map[string]bool{},
		learnt: true, up: true, loc: time.UTC, half: true}
	for id, name := range h.Areas {
		v.areas[id] = &area{name: name}
	}
	for _, id := range sorted(h.Things) {
		t := h.Things[id]
		v.things[id], v.at[id] = &row{t.S, t.A}, t.Area
		v.areas[t.Area].has = append(v.areas[t.Area].has, id)
	}
	return v
}

func readLayout(t testing.TB, dir, name string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := fromYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// differs says where two JSON trees are not the same.
func differs(at string, want, have any) []string {
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			break
		}
		var out []string
		for _, k := range sorted(w) {
			if _, some := h[k]; !some {
				out = append(out, fmt.Sprintf("%s.%s is not there, not %v", at, k, w[k]))
				continue
			}
			out = append(out, differs(at+"."+k, w[k], h[k])...)
		}
		for _, k := range sorted(h) {
			if _, some := w[k]; !some {
				out = append(out, fmt.Sprintf("%s.%s is there: %v", at, k, h[k]))
			}
		}
		return out
	case []any:
		h, ok := have.([]any)
		if !ok || len(h) != len(w) {
			break
		}
		var out []string
		for i := range w {
			out = append(out, differs(fmt.Sprintf("%s[%d]", at, i), w[i], h[i])...)
		}
		return out
	}
	if reflect.DeepEqual(want, have) {
		return nil
	}
	return []string{fmt.Sprintf("%s is %.150v, not %.150v", at, have, want)}
}

func tree(t testing.TB, v any) (out any) {
	t.Helper()
	raw, ok := v.([]byte)
	if !ok {
		raw, _ = json.Marshal(v)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// What BRUH Cast's own Python makes of three layouts is what comes out here. The files in testdata were
// written by it. With PAGES_GOLDEN set to a folder of the same kind, that is compared as well.
func TestSameAsCast(t *testing.T) {
	t.Parallel()
	dirs := []string{"testdata"}
	if d := os.Getenv("PAGES_GOLDEN"); d != "" {
		dirs = append(dirs, d)
	}
	for _, dir := range dirs {
		var cases []struct {
			Layout, Area, Theme, Part string
			Room                      any
			States                    map[string]any
			Presses                   map[string][]any
			Charts                    map[string]map[string]any
			Cameras                   []string
		}
		raw, err := os.ReadFile(filepath.Join(dir, "want.json"))
		if err == nil {
			err = json.Unmarshal(raw, &cases)
		}
		if err != nil {
			t.Fatal(err)
		}
		h := readHouse(t, dir)
		for _, c := range cases {
			at := fmt.Sprint(dir, " ", c.Layout, " ", c.Theme)
			v, doc := h.view(), readLayout(t, dir, c.Layout)
			m, err := build(v, doc, asks{name: h.Areas[c.Area], when: c.Theme, part: c.Part, icons: h.Icons})
			if err != nil {
				t.Errorf("%s: %v", at, err)
				continue
			}
			if m.wrong != nil || len(m.wants) > 0 {
				t.Errorf("%s: %v, wants %v", at, m.wrong, m.wants)
			}
			bad := differs("room", c.Room, tree(t, m.room))
			bad = append(bad, differs("states", tree(t, c.States), tree(t, m.states(v.things)))...)
			presses := map[string]any{}
			for name, p := range m.presses {
				if presses[name] = []any{"now"}; p.now == nil {
					presses[name] = []any{p.action, p.of, p.data}
				}
			}
			bad = append(bad, differs("presses", tree(t, c.Presses), tree(t, presses))...)
			for key, want := range c.Charts {
				is := m.charts[key]
				if is == nil {
					bad = append(bad, key+" is not there")
					continue
				}
				have := map[string]any{}
				if len(is.Rows) > 0 {
					have["rows"] = is.Rows
				}
				if len(is.Weather) > 0 {
					have["weather"] = is.Weather
				}
				bad = append(bad, differs(key, tree(t, want), tree(t, have))...)
			}
			if !slices.Equal(sorted(m.cameras), c.Cameras) {
				bad = append(bad, fmt.Sprint("cameras are ", sorted(m.cameras)))
			}
			if len(bad) > 0 {
				t.Errorf("%s: %d differences\n%s", at, len(bad), strings.Join(bad[:min(len(bad), 25)], "\n"))
			}
		}
	}
}
