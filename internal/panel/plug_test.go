package panel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlug(t *testing.T) {
	answers := map[string]string{
		"config/device_registry/list": `[{"id":"t","manufacturer":"OpenIgor","name":"Tablet","area_id":"den"},{"id":"p","manufacturer":"Other","name":"Plug","area_id":"den"}]`,
		"config/area_registry/list":   `[]`,
		"config/entity_registry/list": `[{"entity_id":"sensor.tablet_battery","unique_id":"AA-sensor-battery","device_id":"t"},{"entity_id":"sensor.tablet_battery_voltage","unique_id":"AA-sensor-battery_voltage","device_id":"t"},
			{"entity_id":"switch.tablet_mute","unique_id":"m","device_id":"t"},{"entity_id":"switch.near","unique_id":"n","device_id":"p"},{"entity_id":"switch.led","unique_id":"l","device_id":"p","entity_category":"config"}]`,
		"get_states": `[{"entity_id":"switch.a_lamp","state":"on","attributes":{"friendly_name":"A lamp"}},{"entity_id":"switch.far","state":"on","attributes":{"friendly_name":"Far","device_class":"outlet"}},
			{"entity_id":"switch.near","state":"on","attributes":{"friendly_name":"Near","device_class":"outlet"}},{"entity_id":"switch.led","state":"on"},{"entity_id":"switch.tablet_mute","state":"on"},{"entity_id":"light.x","state":"on"}]`,
	}
	var kept []byte
	mux := http.NewServeMux()
	mux.Handle("/ws", homeAssistant(answers))
	mux.HandleFunc("/config/automation/config/openigor_battery_t", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodPost:
			kept, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"result":"ok"}`))
		case r.Method == http.MethodDelete:
			kept = nil
			_, _ = w.Write([]byte(`{"result":"ok"}`))
		case kept == nil:
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write(kept)
		}
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	h := House{URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/ws", REST: s.URL, Token: "good"}
	ctx := context.Background()
	o, err := h.Held(ctx, "t")
	if err != nil || o.Battery != "sensor.tablet_battery" || o.Plug != "" || o.Low != lowest || o.High != highest {
		t.Fatalf("%+v %v", o, err)
	}
	var names []string
	for _, p := range o.Plugs {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "Near,Far,A lamp" { // the outlet in the same room first, none of the device's own
		t.Error(names)
	}
	for _, bad := range []struct {
		plug      string
		low, high int
	}{{"switch.near", 50, 55}, {"switch.near", 5, 80}, {"switch.near", 40, 100}, {"switch.none", 40, 80}, {"switch.tablet_mute", 40, 80}} {
		if h.Hold(ctx, "t", bad.plug, bad.low, bad.high) == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	if kept != nil {
		t.Error("an automation was made by a refused one")
	}
	if err := h.Hold(ctx, "t", "switch.near", 35, 75); err != nil {
		t.Fatal(err)
	}
	var a struct{ Alias, Mode string }
	if json.Unmarshal(kept, &a) != nil || a.Alias != "Battery of Tablet" || a.Mode != "single" {
		t.Errorf("%s", kept)
	}
	if o, err = h.Held(ctx, "t"); err != nil || o.Plug != "switch.near" || o.Low != 35 || o.High != 75 || !strings.Contains(o.Words, "below: 35") {
		t.Errorf("%+v %v", o, err)
	}
	if err := h.Hold(ctx, "t", "", 35, 75); err != nil || kept != nil {
		t.Error("it was not taken away", err)
	}
}
