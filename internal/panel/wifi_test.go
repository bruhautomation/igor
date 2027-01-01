package panel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/igor/internal/settings"
)

// The network of a device can be seen and changed from Home Assistant, and why it did not work comes back in the device's words.
func TestWifi(t *testing.T) {
	_, s, h := device(t, "Hall", "ring", "mic")
	var got []string
	s.Wifi = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		if strings.Contains(string(b), "short") {
			http.Error(w, "A Wi-Fi password has 8 to 63 characters.", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"name":"Home"}`))
	})
	h.Config.Handler = s.Handler() // it has its Wi-Fi only now
	p := &Panel{Dir: t.TempDir(), Find: func(context.Context) ([]Found, error) {
		return []Found{{ID: "a", Name: "Hall", Address: strings.TrimPrefix(h.URL, "http://"), Code: s.Code()}}, nil
	}}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	ask := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, "http://ha"+path, strings.NewReader(body))
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	_, all := ask("GET", "/api/devices", "")
	var j struct {
		Book []struct {
			ID    string
			Parts []settings.Section
		}
		Where   map[string]string
		Devices []struct{ Is struct{ Wifi bool } }
	}
	if err := json.Unmarshal([]byte(all), &j); err != nil || len(j.Devices) != 1 || !j.Devices[0].Is.Wifi || len(j.Book) != len(settings.Pages) || j.Where["gesture.two.tap"] == "gestures" {
		t.Fatalf("%v %+v", err, j)
	}
	if code, b := ask("GET", "/api/wifi/a", ""); code != 200 || b != `{"name":"Home"}` {
		t.Error(code, b)
	}
	if code, b := ask("POST", "/api/wifi/a/join", `{"Name":"Home","Password":"short"}`); code != http.StatusConflict || b != "A Wi-Fi password has 8 to 63 characters." {
		t.Error(code, b)
	}
	if code, _ := ask("POST", "/api/wifi/a/again", "{}"); code != 200 {
		t.Error(code)
	}
	if code, _ := ask("POST", "/api/wifi/a/../erase", "{}"); code == 200 {
		t.Error("something else was passed on")
	}
	if code, _ := ask("POST", "/api/wifi/b/again", "{}"); code != http.StatusNotFound {
		t.Error("nobody is there, and it was", code)
	}
	if len(got) != 3 || got[1] != `POST /api/wifi/join {"Name":"Home","Password":"short"}` {
		t.Error(got)
	}
}
