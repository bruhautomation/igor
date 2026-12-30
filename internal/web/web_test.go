package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/openigor/internal/settings"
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
