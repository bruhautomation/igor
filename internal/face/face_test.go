package face

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const plain = `{"igor":1,"name":"One","use":["home"],"parts":[{"kind":"text","at":[10,10,300,80],"text":"{time}","size":60}]}`

func TestRefusals(t *testing.T) {
	if _, err := ReadFace([]byte(plain), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFace([]byte(strings.Replace(plain, `"size":60`, `"size":60,"off":true,"when":"no_weather+no_calendar"`, 1)), nil); err != nil {
		t.Error(err)
	}
	for with, want := range map[string]string{
		strings.Replace(plain, `"igor":1`, `"igor":2`, 1):                             "version",
		strings.Replace(plain, `"home"`, `"kitchen"`, 1):                              "use",
		strings.Replace(plain, `{time}`, `{tiem}`, 1):                                 "{tiem}",
		strings.Replace(plain, `[10,10,300,80]`, `[1200,10,300,80]`, 1):               "leaves the page",
		strings.Replace(plain, `"size"`, `"sise"`, 1):                                 "sise",
		strings.Replace(plain, `"kind":"text"`, `"kind":"script"`, 1):                 "no such kind",
		strings.Replace(plain, `"size":60`, `"size":60,"font":"fancy"`, 1):            "fancy",
		strings.Replace(plain, `"size":60`, `"size":60,"color":"javascript"`, 1):      "not a color",
		strings.Replace(plain, `"use"`, `"background":{"image":"../x.png"},"use"`, 1): "x.png",
		strings.Replace(plain, `"use"`, `"fonts":{"f":"a.ttf"},"use"`, 1):             "a.ttf",
		strings.Replace(plain, `"size":60`, `"size":60,"when":"weather+rain"`, 1):     "rain",
		strings.Replace(plain, `"size":60`, `"size":60,"when":"weather+"`, 1):         "when",
		plain + `{}`: "after its end",
	} {
		if _, err := ReadFace([]byte(with), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	bad := strings.Replace(plain, `"use"`, `"fonts":{"f":"a.ttf"},"use"`, 1)
	if _, err := ReadFace([]byte(bad), map[string][]byte{"a.ttf": []byte("no font at all")}); err == nil {
		t.Error("a broken font was taken")
	}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 3000, 2000)))
	big := strings.Replace(plain, `"use"`, `"background":{"image":"a.png"},"use"`, 1)
	if _, err := ReadFace([]byte(big), map[string][]byte{"a.png": b.Bytes()}); err == nil || !strings.Contains(err.Error(), "3000") {
		t.Error("a picture too large was taken:", err)
	}
	if _, err := ReadFace([]byte(plain), map[string][]byte{"../../a": nil}); err == nil {
		t.Error("a file left its folder")
	}
}

func TestTheme(t *testing.T) {
	good := `{"igor":1,"name":"T","colors":{"top":"#000000","low":"#000000","text":"#ffffff","quiet":"#aaaaaa","accent":"#88ccff","on_accent":"#000000"}}`
	if _, err := ReadTheme([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{`"text":"#ffffff"`: `"text":"#222222"`, `"name":"T"`: `"name":"T","settings":{"voice.mute":false}`, `"top":"#000000",`: ``} {
		if _, err := ReadTheme([]byte(strings.Replace(good, from, to, 1))); err == nil {
			t.Errorf("%s was taken", to)
		}
	}
	for _, k := range []string{"device.name", "voice.word", "update.auto", "sound.level", "lights", "clocks.x"} {
		if May(k) {
			t.Errorf("a theme may change %s", k)
		}
	}
}

func TestShelf(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir)
	p := Pack{Kind: "face", ID: "own-one", Doc: json.RawMessage(plain)}
	if err := l.Put(p); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "own-", "own-../x", "own-A", ""} {
		if l.Put(Pack{Kind: "face", ID: id, Doc: p.Doc}) == nil {
			t.Errorf("the id %q was taken", id)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "own-broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	l = Open(dir) // it is there after a restart, and a broken one harms nothing
	f, v := l.Face("own-one")
	if f == nil || len(l.All()) != 1 || v == "" {
		t.Fatal("it was not kept")
	}
	if o := l.Offers("home"); len(o) != 1 || o[0].Name != "One" || len(l.Offers("screensaver")) != 0 || len(l.Offers("theme")) != 0 {
		t.Error(o)
	}
	l.Spoil("own-one")
	if f, _ := l.Face("own-one"); f != nil {
		t.Error("a face that fails is shown again")
	}
	p.Doc = json.RawMessage(strings.Replace(plain, "{time}", "{hour}", 1))
	if err := l.Put(p); err != nil {
		t.Fatal(err)
	}
	if f, w := l.Face("own-one"); f == nil || w == v {
		t.Error("the mended one is not shown")
	}
	if err := l.Drop("own-one"); err != nil || len(l.All()) != 0 {
		t.Error("it is still there", err)
	}
	if f, _ := (*Shelf)(nil).Face("own-one"); f != nil {
		t.Error("no shelf has one")
	}
}
