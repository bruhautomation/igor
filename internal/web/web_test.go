package web

import (
	"errors"
	"github.com/bruhautomation/igor/internal/face"
	"image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bruhautomation/igor/internal/settings"
)

func server(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	set, err := settings.Open(dir, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Set: set, Name: func() string { return "Test" }, Node: "test", Up: func() bool { return false }, House: func() string { return "" },
		More: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("bench")) })}
	if err := s.Setup(dir); err != nil {
		t.Fatal(err)
	}
	return s
}

func ask(s *Server, method, path, body string, with func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://192.0.2.7"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if method == "POST" {
		r.Header.Set("X-Igor", "1") // as our own page does
	}
	if with != nil {
		with(r)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

// Nobody sees or changes anything without the code or the key.
func TestNobodyGetsIn(t *testing.T) {
	s := server(t)
	for _, c := range [][3]string{{"GET", "/api/state", ""}, {"POST", "/api/set", `{"key":"voice.mute","value":true}`}, {"POST", "/api/signin", `{}`}, {"GET", "/api/screen.png", ""}} {
		if w := ask(s, c[0], c[1], c[2], nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s gave %d", c[0], c[1], w.Code)
		}
		if w := ask(s, c[0], c[1], c[2], func(r *http.Request) { r.Header.Set("X-Igor-Key", strings.Repeat("0", 48)) }); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a wrong key gave %d", c[0], c[1], w.Code)
		}
	}
	if w := ask(s, "GET", "/bench/health", "", nil); w.Code != http.StatusNotFound {
		t.Error("the bench answers a stranger with", w.Code)
	}
	if w := ask(s, "GET", "/bench/health", "", func(r *http.Request) { r.Header.Set("X-Igor-Key", s.key) }); w.Code != http.StatusOK {
		t.Error("the bench gives the key's owner", w.Code)
	}
	if s.Set.Is("voice.mute") {
		t.Error("a stranger changed a setting")
	}
}

// The code lets a browser in, a few wrong ones shut the door for a while, and the bench stays closed.
func TestCode(t *testing.T) {
	s := server(t)
	w := ask(s, "POST", "/api/enter", `{"code":"`+s.Code()+`"}`, nil)
	if w.Code >= 300 || len(w.Result().Cookies()) != 1 {
		t.Fatalf("the right code gave %d %s", w.Code, w.Body)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode && c.SameSite != http.SameSiteStrictMode {
		t.Error("another page could use this:", c)
	}
	in := func(r *http.Request) { r.AddCookie(c) }
	if w := ask(s, "GET", "/api/state", "", in); w.Code != http.StatusOK {
		t.Error("let in, and then", w.Code)
	}
	if w := ask(s, "GET", "/bench/health", "", in); w.Code != http.StatusNotFound {
		t.Error("the bench is not for browsers:", w.Code)
	}
	s = server(t)
	wrong := "000000"
	if s.Code() == wrong {
		wrong = "111111"
	}
	for range 20 {
		if w := ask(s, "POST", "/api/enter", `{"code":"`+wrong+`"}`, nil); w.Code < 400 {
			t.Fatal("a wrong code gave", w.Code)
		}
	}
	if w := ask(s, "POST", "/api/enter", `{"code":"`+s.Code()+`"}`, nil); w.Code < 400 {
		t.Error("after 20 wrong ones the right one gets in at once")
	}
}

// Another site cannot reach it through somebody's browser.
func TestOtherSites(t *testing.T) {
	s := server(t)
	if w := ask(s, "GET", "/", "", func(r *http.Request) { r.Host = "bad.example.com" }); w.Code < 400 {
		t.Error("it answers to a stranger's name with", w.Code)
	}
	// Somebody who was let in opens a bad page: its form can bring the cookie, but not our header.
	c := ask(s, "POST", "/api/enter", `{"code":"`+s.Code()+`"}`, nil).Result().Cookies()[0]
	w := ask(s, "POST", "/api/set", `{"key":"voice.mute","value":true}`, func(r *http.Request) { r.AddCookie(c); r.Header.Del("X-Igor") })
	if w.Code < 400 || s.Set.Is("voice.mute") {
		t.Error("it takes orders from another site:", w.Code)
	}
}

// The way back from Home Assistant is one that it accepts and that the browser finds.
func TestWayBack(t *testing.T) {
	s := server(t)
	s.Node = "hall-1"
	var client string
	s.SignIn = func(_, c, _ string) error { client = c; return nil }
	c := ask(s, "POST", "/api/enter", `{"code":"`+s.Code()+`"}`, nil).Result().Cookies()[0]
	for _, q := range []struct{ host, name, want string }{
		{"192.168.1.9", "false", "http://192.168.1.9/"},
		{"192.0.2.7", "true", "http://hall-1.local/"},
		{"192.0.2.7", "false", "http://192.0.2.7.nip.io/"},
		{"192.0.2.7:8080", "false", "http://192.0.2.7.nip.io:8080/"},
	} {
		w := ask(s, "POST", "/api/signin", `{"url":"http://ha.local:8123","name":`+q.name+`}`, func(r *http.Request) { r.Host = q.host; r.AddCookie(c) })
		u, err := url.Parse(w.Body.String())
		if err != nil || u.Query().Get("client_id") != q.want || u.Query().Get("redirect_uri") != q.want+"signed-in" {
			t.Fatalf("%s: %s", q.host, w.Body)
		}
		back, _ := url.Parse(q.want)
		w = ask(s, "GET", "/signed-in?code=x&state="+u.Query().Get("state"), "", func(r *http.Request) { r.Host = back.Host })
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "http://"+q.host+"/" || client != q.want {
			t.Errorf("%s: %d to %s as %s", q.host, w.Code, w.Header().Get("Location"), client)
		}
	}
	// Begun on another page, there is nothing to go back to.
	w := ask(s, "POST", "/api/signin", `{"url":"http://ha.local:8123","back":true}`, func(r *http.Request) { r.Host = "192.168.1.9:80"; r.AddCookie(c) })
	u, _ := url.Parse(w.Body.String())
	if w = ask(s, "GET", "/signed-in?code=x&state="+u.Query().Get("state"), "", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Signed in") || client != "http://192.168.1.9/" {
		t.Errorf("%d as %s: %s", w.Code, client, w.Body)
	}
	if w := ask(s, "GET", "/", "", func(r *http.Request) { r.Host = "bad.nip.io" }); w.Code < 400 {
		t.Error("it answers to any name there")
	}
}

// Somebody without the code may say where Home Assistant is, but only to a device that belongs to none.
func TestLost(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	lost := true
	s := &Server{Set: set, Name: func() string { return "" }, Up: func() bool { return false }, House: func() string { return "" }, Lost: func() bool { return lost }, Homed: func() string { return "x" }}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	ask := func(method, body string, head bool) int {
		r := httptest.NewRequest(method, "http://192.0.2.1/api/home", strings.NewReader(body))
		if head {
			r.Header.Set("X-Igor", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := ask("POST", `{"home":"192.0.2.5"}`, false); c == 200 || set.Str("device.home") != "" {
		t.Errorf("another site's page got in: %d", c)
	}
	if c := ask("POST", `{"home":"192.0.2.5"}`, true); c != 200 || set.Str("device.home") != "192.0.2.5" {
		t.Errorf("%d %q", c, set.Str("device.home"))
	}
	lost = false
	if c := ask("POST", `{"home":"192.0.2.6"}`, true); c != 403 || set.Str("device.home") != "192.0.2.5" {
		t.Errorf("%d %q", c, set.Str("device.home"))
	}
	if c := ask("GET", "", true); c != 200 {
		t.Error(c)
	}
}

// shelf is a device's for the page's tests: it draws nothing.
type shelf struct{ *face.Shelf }

func (shelf) Draw(q Picture) (*image.RGBA, error) {
	if q.Show == "bath" {
		return nil, errors.New("there is no such screen")
	}
	return image.NewRGBA(image.Rect(0, 0, 4, 3)), nil
}

func TestOwn(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Set: set, Name: func() string { return "Hall" }, Up: func() bool { return true }, House: func() string { return "" }, Own: shelf{face.Open(t.TempDir())}}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ask := func(key, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://10.0.0.2"+path, strings.NewReader(body))
		r.Header.Set("X-Igor-Key", key)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	const one = `{"kind":"face","id":"own-one","doc":{"igor":1,"name":"One","use":["home"],"parts":[{"kind":"clock","at":[0,0,900,300]}]}}`
	for _, q := range [][3]string{{"GET", "/api/own", ""}, {"GET", "/api/own/own-one", ""}, {"POST", "/api/own", one}, {"POST", "/api/own/picture", one}} {
		if w := ask("nobody", q[0], q[1], q[2]); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s answers a stranger with %d", q[0], q[1], w.Code)
		}
	}
	if w := ask(s.key, "POST", "/api/own", one); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	if w := ask(s.key, "POST", "/api/own", strings.Replace(one, "clock", "clocc", 1)); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "part 1") {
		t.Error(w.Code, w.Body)
	}
	if w := ask(s.key, "GET", "/api/own/own-one", ""); !strings.Contains(w.Body.String(), `"One"`) {
		t.Error(w.Code, w.Body)
	}
	if w := ask(s.key, "GET", "/api/state", ""); !strings.Contains(w.Body.String(), `"own-one"`) {
		t.Error("the state does not say that it is there")
	}
	if w := ask(s.key, "POST", "/api/own/picture", one); w.Header().Get("Content-Type") != "image/png" {
		t.Error(w.Code, w.Body)
	}
	if w := ask(s.key, "POST", "/api/own", `{"id":"own-one"}`); w.Code != http.StatusOK || len(s.Own.All()) != 0 {
		t.Error("it is still there", w.Code)
	}
}
