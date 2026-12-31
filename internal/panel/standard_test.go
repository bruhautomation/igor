package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHouseSettings(t *testing.T) {
	p := &Panel{Dir: t.TempDir()}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	ask := func(p *Panel, method, body string) (int, string) {
		r := httptest.NewRequest(method, "/api/house", strings.NewReader(body))
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	if c, b := ask(p, "POST", `{"set":{"look.color":"blue","saver.after":10,"clock.24":true,"button.action.press":"talk"}}`); c != http.StatusOK || !strings.Contains(b, `"saver.after":10`) {
		t.Error(c, b)
	}
	for _, bad := range []string{`{"set":{"device.name":"Hall"}}`, `{"set":{"nonsense":1}}`, `{"set":{"look.color":["a"]}}`, `[`} {
		if c, b := ask(p, "POST", bad); c != http.StatusBadRequest {
			t.Error(bad, c, b)
		}
	}
	if c, b := ask(p, "POST", `{"set":{"gesture.wake":"talk"}}`); c != http.StatusOK || strings.Contains(b, "gesture.wake") { // there was one once
		t.Error(c, b)
	}
	ask(p, "POST", `{"set":{"look.color":null,"gone.by.now":null}}`)
	again := &Panel{Dir: p.Dir} // it is kept
	if err := again.Setup(); err != nil {
		t.Fatal(err)
	}
	is := func(p *Panel) map[string]any {
		c, b := ask(p, "GET", "")
		var q struct{ House map[string]any }
		if err := json.Unmarshal([]byte(b), &q); c != http.StatusOK || err != nil {
			t.Fatal(c, b)
		}
		return q.House
	}
	h := is(again)
	if h["button.action.press"] != "talk" || h["clock.24"] != true || h["saver.after"] != 10. {
		t.Error(h)
	}
	if _, set := h["look.color"]; set { // each device may have its own, though Igor has a usual one
		t.Error("let go, but still there")
	}
	// The rest is as Igor would have it, without anything that belongs to one place or one device.
	if h["saver.kind"] != "photos" || h["night.bright"] == nil {
		t.Error(h)
	}
	for _, k := range []string{"device.name", "voice.mute", "camera.on", "sound.level", "look.turn", "calendar.of"} {
		if _, set := h[k]; set {
			t.Error("a house begins with", k)
		}
	}
	ask(again, "POST", `{"set":{"calendar.of":"calendar.family"},"reset":["look.color","saver.after"]}`)
	if h = is(again); h["look.color"] != usual()["look.color"] || h["saver.after"] != 5. || h["calendar.of"] != "calendar.family" {
		t.Error(h)
	}
	ask(again, "POST", `{"set":{"calendar.of":null}}`)
	if _, set := is(again)["calendar.of"]; set {
		t.Error("the calendars were not let go")
	}
}
