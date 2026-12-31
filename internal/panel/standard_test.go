package panel

import (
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
	if c, b := ask(p, "POST", `{"set":{"gesture.wake":"talk"}}`); c != http.StatusOK || strings.Contains(b, "gesture") { // there was one once
		t.Error(c, b)
	}
	ask(p, "POST", `{"set":{"look.color":null,"gone.by.now":null}}`)
	again := &Panel{Dir: p.Dir} // it is kept
	if err := again.Setup(); err != nil {
		t.Fatal(err)
	}
	if c, b := ask(again, "GET", ""); c != http.StatusOK || b != `{"house":{"button.action.press":"talk","clock.24":true,"saver.after":10}}` {
		t.Error(c, b)
	}
}
