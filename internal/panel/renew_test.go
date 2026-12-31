package panel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/update"
	"github.com/bruhautomation/openigor/internal/web"
)

const newsOf = "# Changes\n\n## 0.5.1\n\n### App\n\n- a\n\n## 0.5.0\n\n### App\n\n- b\n\n### Devices\n\n- c\n"

func parcels(t *testing.T, dir string, program, system string) {
	t.Helper()
	at := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(at, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	put := func(name string, m update.Manifest, part string, key ed25519.PrivateKey) {
		var b bytes.Buffer
		if err := update.Write(&b, m, map[string]string{part: at}, []string{part}, key); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("program-arm.igor", update.Manifest{Kind: update.Program, Arch: "arm", Version: program}, "igord", nil)
	if system != "" {
		_, key, _ := ed25519.GenerateKey(nil)
		put("system-some-dot.igor", update.Manifest{Kind: update.System, Device: "some-dot", Version: system}, "system.img", key)
	}
}

func TestNext(t *testing.T) {
	dir := t.TempDir()
	parcels(t, dir, "0.5.1", "0.4.5")
	news := filepath.Join(dir, "news")
	if err := os.WriteFile(news, []byte(newsOf), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &Panel{Dir: t.TempDir(), Version: "0.5.1", Programs: dir, News: news}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ version, system, device, want string }{
		{"0.4.2", "0.4.5", "some-dot", "program 0.5.1"},
		{"0.5.0", "0.4.5", "some-dot", ""},             // 0.5.1 is about the app alone
		{"0.5.0", "0.4.0", "some-dot", "system 0.4.5"}, // the system comes first, or by itself
		{"0.4.2", "0.4.0", "some-dot", "system 0.4.5"},
		{"0.4.2", "0.4.0", "", "program 0.5.1"}, // it does not say yet what it is
		{"0.4.2", "0.4.0", "other", "program 0.5.1"},
		{"0.5.0", "0.4.0", "../some-dot", ""},
		{"0.6.0", "0.6.0", "some-dot", ""},
	} {
		n, ok := p.next(&web.State{Version: c.version, Update: web.Update{Can: true, Arch: "arm", Device: c.device, System: c.system}})
		if got := strings.TrimSpace(n.Kind + " " + n.Version); got != c.want || ok != (c.want != "") {
			t.Errorf("%+v got %q", c, got)
		}
	}
	if _, ok := p.next(&web.State{Version: "0.1.0", Update: web.Update{Arch: "arm"}}); ok {
		t.Error("a device that takes nothing was offered something")
	}
	if v := changed("none"); v != "" {
		t.Error(v)
	}
}

// Pressing Install in Home Assistant once brings both parts, and one that fails is not sent for ever.
func TestWish(t *testing.T) {
	p := &Panel{Dir: t.TempDir()}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	if p.wished("a", web.Update{}, true) {
		t.Error("nobody asked")
	}
	if !p.wished("a", web.Update{Wants: true}, true) {
		t.Error("the first was not sent")
	}
	p.based["a"] = time.Now()
	if p.wished("a", web.Update{Said: "taking"}, true) || p.wished("a", web.Update{}, true) {
		t.Error("sent while the device was busy with a system")
	}
	if !p.wished("a", web.Update{Said: "done 0.5.0"}, true) {
		t.Error("the second was not sent")
	}
	if p.wished("a", web.Update{Said: "done 0.5.1"}, false) || len(p.wishes) != 0 {
		t.Error("it does not end")
	}
	n := 0
	for range 10 {
		if p.wished("b", web.Update{Wants: true, Said: "failed it did not run"}, true) {
			n++
		}
	}
	if n != most {
		t.Errorf("sent %d times", n)
	}
}

// A device gets its system and then the program, through the page, and is told only of what is for it.
func TestRenew(t *testing.T) {
	dir := t.TempDir()
	parcels(t, dir, "0.5.1", "0.4.5")
	var got []string
	is := `{"version":"0.4.2","node":"dot","update":{"can":true,"arch":"arm","device":"some-dot","system":"0.4.0"}}`
	d := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/update" {
			m, err := update.Look(r.Body)
			_, _ = io.Copy(io.Discard, r.Body)
			if err != nil {
				t.Error(err)
			}
			got = append(got, m.Kind+" "+m.Version)
			is = strings.Replace(is, `"system":"0.4.0"`, `"system":"0.4.5","said":"done 0.4.5"`, 1)
			return
		}
		_, _ = io.WriteString(w, is)
	}))
	defer d.Close()
	p := &Panel{Dir: t.TempDir(), Version: "0.5.1", Programs: dir, Find: func(context.Context) ([]Found, error) {
		return []Found{{ID: "a", Name: "Dot", Address: strings.TrimPrefix(d.URL, "http://")}}, nil
	}}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	p.kept.Keys["a"] = "key"
	ask := func(method, at string) (int, string) {
		r := httptest.NewRequest(method, at, strings.NewReader("{}"))
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	if _, b := ask("GET", "/api/devices"); !strings.Contains(b, `"newer":"0.4.5"`) {
		t.Error(b)
	}
	for _, want := range []string{`{"kind":"system","version":"0.4.5"}`, `{"kind":"program","version":"0.5.1"}`} {
		if c, b := ask("POST", "/api/update/a"); c != http.StatusOK || b != want {
			t.Error(c, b)
		}
	}
	if strings.Join(got, ", ") != "system 0.4.5, program 0.5.1" {
		t.Error(got)
	}
	is = strings.Replace(is, "0.4.2", "0.5.1", 1)
	if c, _ := ask("POST", "/api/update/a"); c != http.StatusConflict {
		t.Error("there was more to send:", c)
	}
}

// Home Assistant shows beside an update what it brings: the newest that is for the devices, in whole pieces.
func TestTold(t *testing.T) {
	at := filepath.Join(t.TempDir(), "news.md")
	_ = os.WriteFile(at, []byte("# Changelog\n\n## 0.9.0\n\n### App\n\n- **Search.** It finds.\n\n## 0.8.0\n\n### App\n\n- **No.**\n\n### Devices\n\n- **Sound themes:** six.\n  More of it.\n- **"+strings.Repeat("x", 100)+"** y\n- **"+strings.Repeat("z", 160)+"** y\n\n## 0.7.0\n\n### Devices\n\n- **Old.**\n"), 0o644)
	if s := told(at); s != "Sound themes. "+strings.Repeat("x", 100)+"." {
		t.Error(s)
	}
	if s := told("none"); s != "" {
		t.Error(s)
	}
	if s := told("../../homeassistant/CHANGELOG.md"); s == "" || len([]rune(s)) > 255 {
		t.Error(s)
	}
}
