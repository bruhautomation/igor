package panel

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/voice"
	"github.com/bruhautomation/openigor/internal/web"
)

// pupil is a device as far as wake words go.
type pupil struct {
	mu    sync.Mutex
	is    map[string]string
	sound []int16
	asked string
	why   error
}

func (p *pupil) Record(_ context.Context, say string, long time.Duration) ([]int16, error) {
	p.asked = say
	return p.sound, p.why
}
func (p *pupil) Learn(id string, c, m []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.is[id] = voice.Sum(c, m)
	return nil
}
func (p *pupil) Forget(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.is, id)
	return nil
}
func (p *pupil) Own() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	o := map[string]string{}
	for k, v := range p.is {
		o[k] = v
	}
	return o
}

func room(voiced bool) []int16 {
	s := make([]int16, 48000)
	for i := range s {
		s[i] = int16(rand.IntN(40) - 20)
		if voiced && i > 16000 && i < 30000 {
			s[i] += int16(3000 * math.Sin(float64(i)/9))
		}
	}
	return s
}

func TestWords(t *testing.T) {
	_, s, _ := device(t, "Hall", "mic", "speaker")
	d := &pupil{is: map[string]string{}, sound: room(true)}
	s.Words, s.Kin = d, 6054
	h := httptest.NewServer(s.Handler())
	t.Cleanup(h.Close)
	dir := t.TempDir()
	start := func() *Panel {
		p := &Panel{Dir: dir, Find: func(context.Context) ([]Found, error) {
			return []Found{{ID: "a", Name: "Hall", Address: strings.TrimPrefix(h.URL, "http://"), Code: s.Code()}}, nil
		}}
		if err := p.Setup(); err != nil {
			t.Fatal(err)
		}
		p.round(context.Background())
		return p
	}
	p := start()
	call := func(to http.Handler, key, method, path, body string) (int, []byte) {
		r := httptest.NewRequest(method, "http://ha"+path, strings.NewReader(body))
		r.Header.Set("X-Igor", "1")
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		w := httptest.NewRecorder()
		to.ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}
	page := func(method, path, body string) (int, []byte) { return call(p.Handler(), "", method, path, body) }
	for _, bad := range []string{"", "..", "Hey Igor", "???"} {
		b, _ := json.Marshal(map[string]string{"phrase": bad})
		if c, _ := page("POST", "/api/words", string(b)); c == 200 {
			t.Errorf("it took %q", bad)
		}
	}
	if c, b := page("POST", "/api/words", `{"phrase":" Hey  house & co "}`); c != 200 || !strings.Contains(string(b), `"hey_house__co"`) {
		t.Fatal(c, string(b))
	}
	const at = "/api/words/hey_house__co"
	for range 2 {
		if c, b := page("POST", at+"/record", `{"device":"a"}`); c != 200 {
			t.Fatal(c, string(b))
		}
		time.Sleep(2 * time.Millisecond)
	}
	if d.asked != "Hey house & co" {
		t.Error(d.asked)
	}
	if c, _ := page("POST", at+"/train", `{}`); c != 422 {
		t.Error("two recordings are enough to train", c)
	}
	d.sound = room(false)
	if c, b := page("POST", at+"/record", `{"device":"a"}`); c != 422 || !strings.Contains(string(b), "Nobody") {
		t.Error("a silent take was kept", c, string(b))
	}
	d.sound, d.why = nil, errors.New("its microphone is off")
	if c, b := page("POST", at+"/record", `{"device":"a"}`); c != 422 || !strings.Contains(string(b), "microphone is off") {
		t.Error(c, string(b))
	}
	d.sound, d.why = room(true), nil
	for range 4 {
		page("POST", at+"/record", `{"device":"a"}`)
		time.Sleep(2 * time.Millisecond)
	}
	if c, _ := page("POST", at+"/record", `{"device":"a","other":true}`); c != 200 || strings.HasPrefix(d.asked, "Hey") {
		t.Error("other talk", c, d.asked)
	}
	var all struct {
		Words []struct {
			Takes, Other []string
			Model        bool
			Score        *score
			Job          *job
		}
		Trainer, Key string
	}
	look := func() {
		t.Helper()
		_, b := page("GET", "/api/words", "")
		all.Words = nil
		if err := json.Unmarshal(b, &all); err != nil || len(all.Words) != 1 {
			t.Fatal(err, string(b))
		}
	}
	if look(); len(all.Words[0].Takes) != 6 || len(all.Words[0].Other) != 1 {
		t.Fatalf("%+v", all)
	}
	if c, b := page("GET", at+"/take?take="+all.Words[0].Takes[0], ""); c != 200 || string(b[:4]) != "RIFF" {
		t.Error(c)
	}
	for _, bad := range []string{"../word.json", "phrase/../word.json", "phrase/x.txt", "/etc/passwd"} {
		if c, _ := page("GET", at+"/take?take="+bad, ""); c != 404 {
			t.Errorf("%s: %d", bad, c)
		}
		if c, _ := page("POST", at+"/drop", `{"take":"`+bad+`"}`); c != 404 {
			t.Errorf("drop %s: %d", bad, c)
		}
	}
	page("POST", at+"/drop", `{"take":"`+all.Words[0].Takes[0]+`"}`)

	// The computer that trains.
	pc := func(method, path, body string) (int, []byte) {
		return call(p.Trainer(), all.Key, method, "/train/"+path, body)
	}
	if c, _ := call(p.Trainer(), "wrong", "GET", "/train/next", ""); c != 401 {
		t.Error("anybody may train", c)
	}
	if c, _ := pc("GET", "next?name=PC", ""); c != 204 {
		t.Error(c)
	}
	if c, _ := pc("GET", "hey_house__co/takes.zip", ""); c != 410 {
		t.Error("the recordings go out although nobody asked for a training", c)
	}
	if c, b := page("POST", at+"/train", `{}`); c != 200 {
		t.Fatal(c, string(b))
	}
	p = start() // a restart in between is no matter
	if c, b := pc("GET", "next?name=PC", ""); c != 200 || !strings.Contains(string(b), "Hey house") {
		t.Fatal(c, string(b))
	}
	_, b := pc("GET", "hey_house__co/takes.zip", "")
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, ".wav") {
			n++
		} else {
			r, _ := f.Open()
			held, _ := io.ReadAll(r)
			if strings.Count(string(held), ".wav") != 1 {
				t.Error("held out:", string(held))
			}
		}
	}
	if n != 6 {
		t.Error(n, "recordings in the parcel")
	}
	pc("POST", "hey_house__co/said", `{"said":"Training, 5 minutes so far."}`)
	if look(); all.Trainer != "PC" || all.Words[0].Job.Is != "training" || all.Words[0].Job.By != "PC" {
		t.Errorf("%+v", all.Words[0].Job)
	}
	c1, _ := os.ReadFile("../../base/models/hey_jarvis.json")
	m1, _ := os.ReadFile("../../base/models/hey_jarvis.tflite")
	model := func(m []byte) string {
		b, _ := json.Marshal(map[string]any{"Config": json.RawMessage(c1), "Model": m})
		return string(b)
	}
	if c, _ := pc("POST", "hey_house__co/model", model([]byte("junk"))); c != 422 {
		t.Error("junk is taken for a model", c)
	}
	if c, b := pc("POST", "hey_house__co/model", model(m1)); c != 200 {
		t.Fatal(c, string(b))
	}
	if look(); !all.Words[0].Model || all.Words[0].Job != nil || all.Words[0].Score.Of != 5 {
		t.Errorf("%+v", all.Words[0])
	}
	p.round(context.Background())
	first := d.Own()["hey_house__co"]
	cfg, m2 := p.words.model("hey_house__co")
	if first == "" || first != voice.Sum(tight(cfg), m2) || !strings.Contains(string(cfg), "Hey house") {
		t.Fatal("the device did not get it as it is", first, string(cfg))
	}
	d.is["theirs"] = "x" // not from here: it is left alone
	if c, _ := page("POST", at+"/delete", `{}`); c != 200 {
		t.Error(c)
	}
	p = start()
	if o := d.Own(); len(o) != 1 || o["theirs"] == "" {
		t.Error("after it was deleted the device has", o)
	}
	var _ web.Words = d
}
