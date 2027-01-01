package ha

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestEvents(t *testing.T) {
	z := time.FixedZone("there", -5*3600)
	ask := func(_ context.Context, q map[string]any) (json.RawMessage, error) {
		if q["type"] == "config/entity_registry/get_entries" {
			return json.RawMessage(`{"calendar.a":{"options":{"calendar":{"color":"green"}}},"calendar.b":{"options":{}},"calendar.gone":null}`), nil
		}
		switch q["target"].(map[string]any)["entity_id"] {
		case "calendar.a":
			return json.RawMessage(`{"response":{"calendar.a":{"events":[
				{"start":"2026-12-24","end":"2026-12-26","summary":"🎄 Away  from home"},
				{"start":"2026-12-24T14:00:00+00:00","end":"2026-12-24T15:00:00+00:00","summary":"Dentist","location":"Main Street 5\nTown"},
				{"start":"2026-12-25T09:00:00-05:00","end":"2026-12-25T10:00:00-05:00","summary":"Off","status":"CANCELLED"},
				{"start":"soon","end":"later","summary":"Nonsense"}]}}}`), nil
		case "calendar.b":
			return json.RawMessage(`{"response":{"calendar.b":{"events":[{"start":"2026-12-24T07:30:00-05:00","end":"","summary":"🎁"}]}}}`), nil
		}
		return nil, errors.New("away")
	}
	all := []Calendar{{ID: "calendar.gone"}, {ID: "calendar.b"}, {ID: "calendar.a"}}
	Tint(context.Background(), all, ask)
	if all[0].ID != "calendar.a" || all[0].Color != named["green"] || all[1].Color != hues[1] || all[2].Color != hues[2] {
		t.Errorf("%+v", all)
	}
	from := time.Date(2026, 12, 24, 0, 0, 0, 0, z)
	a, err := Events(context.Background(), all, from, from.AddDate(0, 0, 7), ask)
	if err != nil || len(a.Events) != 3 {
		t.Fatalf("%+v %v", a, err)
	}
	one, two, three := a.Events[0], a.Events[1], a.Events[2]
	if !one.Whole || one.Name != "Away from home" || one.End.Sub(one.Start) != 48*time.Hour || one.Start.Hour() != 0 {
		t.Errorf("%+v", one)
	}
	if two.Name != "Busy" || two.Color != hues[1] || !two.End.Equal(two.Start) {
		t.Errorf("%+v", two)
	}
	if three.Name != "Dentist" || three.Start.Hour() != 9 || three.Where != "Main Street 5" || three.Color != named["green"] {
		t.Errorf("%+v", three)
	}
	if _, err := Events(context.Background(), all[2:], from, from.AddDate(0, 0, 7), ask); err == nil {
		t.Error("nobody answered, and it says there is nothing")
	}
}
