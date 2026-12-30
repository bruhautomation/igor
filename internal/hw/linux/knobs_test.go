package linux

import "testing"

func TestKnobs(t *testing.T) {
	for _, k := range []Knob{{Name: "", Value: 1}, {Name: "A"}, {Name: "A", Value: 1.5}, {Name: "A", Value: []any{256}}, {Name: "A", Value: []any{}}} {
		if k.Check() == nil {
			t.Errorf("%+v passed", k)
		}
	}
	for _, k := range []Knob{{Name: "A", Value: 1}, {Name: "A", Value: "On"}, {Name: "A", Value: []any{0, 255}}} {
		if err := k.Check(); err != nil {
			t.Error(err)
		}
	}
}
