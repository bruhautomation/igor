package panel

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/bruhautomation/igor/internal/face"
)

// A set of sounds can be copied like all else. The copy is changed in place, on the devices that use it, and what was
// before comes back, also when one of its sounds was deleted since.
func TestSoundSets(t *testing.T) {
	f := newFlat(t, "Den", "Hall")
	use := func(id string) {
		t.Helper()
		var is struct {
			Sets map[string]map[string]any
			Bad  map[string]string
		}
		if err := json.Unmarshal([]byte(f.good("POST", "/api/library/use", `{"kind":"sounds","id":"`+id+`","devices":["a","b"]}`)), &is); err != nil || len(is.Bad) > 0 || len(is.Sets) != 2 {
			t.Fatal(err, is)
		}
		for i, d := range []string{"a", "b"} {
			if bad := f.sets[i].SetAll(is.Sets[d]); len(bad) > 0 {
				t.Fatal(bad)
			}
		}
	}
	plays := func(i int, key, want string) {
		t.Helper()
		if is := f.sets[i].Str(key); is != want {
			t.Errorf("%s of %d is %s, not %s", key, i, is, want)
		}
	}
	mine := func(id string) sight {
		t.Helper()
		for _, o := range f.lib().Mine {
			if o.ID == id {
				return o
			}
		}
		t.Fatal("the library has no", id)
		return sight{}
	}

	f.good("POST", "/api/library/copy", `{"kind":"sounds","id":"glass-bells"}`, `"id":"own-my-glass-bells"`, `"from":"glass-bells"`)
	use("own-my-glass-bells")
	o := mine("own-my-glass-bells")
	heard, _ := o.Set["sound.heard"].(string)
	timer, _ := o.Set["sound.timer"].(string)
	if len(o.On) != 2 || !strings.HasPrefix(heard, "own-") || len(o.Set) != 8 {
		t.Fatalf("the copy is %+v", o)
	}
	plays(0, "sound.heard", heard)
	first := o.Versions[0].V

	// It is changed where it is used; a device that is away gets it later, and one that sounds otherwise by now does not.
	f.away[1] = true
	f.good("POST", "/api/library/save", `{"id":"own-my-glass-bells","doc":{"igor":1,"name":"Bells","theme":"felt","sounds":{"heard":"none"}}}`, `"Hall: `)
	plays(0, "sound.theme", "felt")
	plays(0, "sound.heard", "none")
	plays(0, "sound.timer", "theme")
	plays(1, "sound.heard", heard)
	f.away[1] = false
	f.lib()
	plays(1, "sound.heard", "none")
	_ = f.sets[1].Set("sound.heard", "theme")

	// The sound can go now, and its old version still has it.
	f.good("POST", "/api/sounds/"+timer, `{}`)
	f.good("POST", "/api/library/save", `{"id":"own-my-glass-bells","back":"`+first+`"}`, `"bad":null`)
	plays(0, "sound.heard", heard)
	plays(0, "sound.timer", timer)
	plays(1, "sound.timer", "theme")
	if o := mine("own-my-glass-bells"); len(o.Versions) != 2 || len(o.On) != 1 {
		t.Errorf("it has %+v", o)
	}
	if n, b := f.ask_("POST", "/api/sounds/"+timer, `{}`); n == http.StatusOK || !strings.Contains(b, "My Glass bells") {
		t.Errorf("a sound of a set went: %d %s", n, b)
	}

	// The gallery takes it, and it has a picture.
	b := f.good("GET", "/api/library/own-my-glass-bells/folder.zip", "")
	z, err := zip.NewReader(bytes.NewReader([]byte(b)), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := z.Open("my-glass-bells/sounds.json")
	var is bytes.Buffer
	_, _ = is.ReadFrom(doc)
	if err := face.ReadSounds(is.Bytes(), func(n string) ([]byte, error) {
		r, err := z.Open("my-glass-bells/" + n)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		_, err = b.ReadFrom(r)
		return b.Bytes(), err
	}); err != nil {
		t.Error(err)
	}
	f.good("GET", "/api/library/own-my-glass-bells/picture.png", "", "PNG")

	// What comes with Igor can be a beginning too, and choosing it lets go of the owner's own.
	f.good("POST", "/api/library/copy", `{"kind":"sounds","id":"kalimba"}`, `"wants":{"sound.theme":"kalimba"}`)
	use("kalimba")
	plays(0, "sound.theme", "kalimba")
	plays(0, "sound.timer", "theme")
	if o := mine("own-my-glass-bells"); len(o.On) != 0 {
		t.Errorf("nobody uses it, and it says %v", o.On)
	}
	f.good("POST", "/api/library/save", `{"id":"own-my-kalimba","doc":{"igor":1,"name":"My Kalimba","theme":"wood"}}`)
	plays(0, "sound.theme", "kalimba") // it has the one of Igor

	for _, doc := range []string{`{"igor":1,"name":"X"}`, `{"igor":1,"name":"X","theme":"no"}`, `{"igor":1,"name":"X","sounds":{"bark":"none"}}`, `{"igor":1,"name":"X","sounds":{"timer":"own-0000000000"}}`, `{"igor":1,"name":"X","sounds":{"timer":"../x"}}`} {
		if n, b := f.ask_("POST", "/api/library/save", `{"id":"own-my-kalimba","doc":`+doc+`}`); n != http.StatusUnprocessableEntity {
			t.Errorf("%s was taken: %d %s", doc, n, b)
		}
	}
	f.good("POST", "/api/library/save", `{"id":"own-my-glass-bells","gone":true}`)
}
