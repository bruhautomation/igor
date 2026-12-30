package pages

import (
	"encoding/json"
	"os"
	"slices"
)

// Pretend is a house out of a file, for work on the editor without Home Assistant: "areas" with their
// names, and "things" each with its "area", its state "s" and its attributes "a". Do not Run it.
func Pretend(file string) (*Live, error) {
	l := &Live{}
	l.is = view{things: map[string]*row{}, items: map[string]item{}, areas: map[string]*area{}, at: map[string]string{}, hidden: map[string]bool{}, learnt: true, up: true, turn: 1, half: true}
	b, err := os.ReadFile(file)
	if err != nil {
		return l, err
	}
	var h struct {
		Areas  map[string]string
		Things map[string]struct {
			Area, S string
			A       map[string]any
		}
	}
	if err := json.Unmarshal(b, &h); err != nil {
		return l, err
	}
	for id, n := range h.Areas {
		l.is.areas[id] = &area{name: n}
	}
	for id, t := range h.Things {
		l.is.things[id] = &row{s: t.S, a: t.A}
		if a := l.is.areas[t.Area]; a != nil {
			l.is.at[id] = t.Area
			a.has = append(a.has, id)
		}
	}
	for _, a := range l.is.areas {
		slices.Sort(a.has)
	}
	return l, nil
}
