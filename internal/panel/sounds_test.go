package panel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/web"
)

// player is a device as far as sounds go.
type player struct {
	*audio.Library
	tried string
}

func (p *player) Try(id, kind string) error { p.tried = id + " " + kind; return nil }

// mono is a file as the page makes one.
func mono(seconds float64) []byte {
	n := int(seconds * hw.Rate)
	b := make([]byte, 44+2*n)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], hw.Rate)
	le.PutUint32(b[28:], 2*hw.Rate)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(2*n))
	for i := range n {
		le.PutUint16(b[44+2*i:], uint16(int16(3000-6000*(i/40%2))))
	}
	return b
}

// A sound the owner adds reaches every device, can be chosen there and by the house, gets its new name, and
// leaves again without anything asking for it any longer.
func TestOwnSounds(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	d := &player{Library: audio.Shelf(t.TempDir())}
	s := &web.Server{Set: set, Name: func() string { return "Den" }, Up: func() bool { return true }, House: func() string { return "" }, Sounds: d}
	if err := s.Setup(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	dev := httptest.NewServer(s.Handler())
	defer dev.Close()
	p := &Panel{Dir: t.TempDir(), Find: func(context.Context) ([]Found, error) {
		return []Found{{ID: "a", Name: "Den", Address: strings.TrimPrefix(dev.URL, "http://"), Code: s.Code()}}, nil
	}}
	if err := p.Setup(); err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	ask := func(method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Igor", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if n, b := ask("GET", "/api/devices", ""); n != 200 || !strings.Contains(b, `"sounds":{}`) {
		t.Fatal(n, b)
	}
	send := func(name string, b []byte) (int, string) {
		return ask("POST", "/api/sounds", `{"Name":"`+name+`","Wav":"`+base64.StdEncoding.EncodeToString(b)+`"}`)
	}
	for _, b := range [][]byte{nil, []byte("RIFF"), []byte(strings.Repeat("x", 9000)), mono(31), append(mono(1), 0, 0)} {
		if n, _ := send("Bad", b); n != http.StatusUnprocessableEntity {
			t.Errorf("%d bytes: %d", len(b), n)
		}
	}
	if n, _ := send(" ", mono(1)); n != http.StatusUnprocessableEntity {
		t.Error("a sound without a name")
	}
	n, b := send("Ding", mono(1))
	if n != 200 || len(d.Own()) != 1 {
		t.Fatal(n, b, d.Own())
	}
	id := p.tunes.all()[0].ID
	if d.Own()[id] != "Ding" || d.Sound(id) == nil {
		t.Error("the device has", d.Own())
	}
	if n, b := ask("GET", "/api/sound/"+id, ""); n != 200 || !bytes.Equal([]byte(b), mono(1)) {
		t.Error("it cannot be heard:", n)
	}
	for path, want := range map[string]int{"wake": 200, "bell": 200, "hear": 200, "clicky?as=press": 200, "same?as=release&of=thock": 200, "none": 404, "own-0000000000": 404, "..%2Fkeys%2Fclicky": 404} {
		if n, b := ask("GET", "/api/sound/"+path, ""); n != want || n == 200 && len(b) < 1000 {
			t.Errorf("%s: %d, %d bytes", path, n, len(b))
		}
	}
	if n, _ := ask("POST", "/api/try/a", `{"id":"`+id+`","kind":"loop"}`); n != 200 || d.tried != id+" loop" {
		t.Error("not tried:", n, d.tried)
	}
	if n, b := ask("POST", "/api/house", `{"set":{"sound.timer":"`+id+`"}}`); n != 200 || !strings.Contains(b, id) {
		t.Error("the house does not take it:", n, b)
	}
	if n, _ := ask("POST", "/api/sounds/"+id, `{"name":"Dong"}`); n != 200 || d.Own()[id] != "Dong" {
		t.Error("the old name stays:", d.Own())
	}
	if n, _ := ask("POST", "/api/sounds/"+id, `{}`); n != 200 || len(d.Own()) != 0 || p.kept.House["sound.timer"] == id {
		t.Error("it is still there:", d.Own())
	}
	// One that was away in the meantime loses it later, and one that comes back gets what it lacks.
	if err := d.Learn(id, "Dong", mono(1)); err != nil {
		t.Fatal(err)
	}
	send("Other", mono(.5))
	time.Sleep(10 * time.Millisecond)
	if o := d.Own(); len(o) != 1 || o[id] != "" {
		t.Error("the device has", o)
	}
}
