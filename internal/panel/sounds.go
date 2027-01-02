package panel

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
)

// Sounds of the owner's own. The page makes a plain WAV of whatever file somebody chooses, this keeps it, and
// every device that can play gets it. All of it stays in the house.

type tunes struct {
	dir string
	mu  sync.Mutex
	is  map[string]string // their names
}

// theirs is one, as the page shows it.
type theirs struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

func (k *tunes) open(dir string) error {
	k.dir, k.is = dir, map[string]string{}
	b, err := os.ReadFile(k.at("names.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err == nil {
		err = json.Unmarshal(b, &k.is)
	}
	if k.is == nil {
		k.is = map[string]string{}
	}
	return err
}

func (k *tunes) at(name string) string { return filepath.Join(k.dir, name) }

// keep has k.mu.
func (k *tunes) keep() error {
	b, _ := json.Marshal(k.is)
	return settings.Write(k.at("names.json"), b)
}

func (k *tunes) wav(id string) []byte {
	if !settings.OwnSound(id) {
		return nil
	}
	b, _ := os.ReadFile(k.at(id + ".wav"))
	return b
}

func (k *tunes) all() []theirs {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := []theirs{}
	for id, name := range k.is {
		one := theirs{ID: id, Name: name}
		if f, err := os.Stat(k.at(id + ".wav")); err == nil {
			one.Seconds = float64(f.Size()-44) / 2 / hw.Rate
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b theirs) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// sane says what is wrong with a file from the page: it sends one channel of 16 bits at the speakers' own rate.
func sane(b []byte) error {
	le := binary.LittleEndian
	if len(b) < 44+hw.Rate/100 || !bytes.HasPrefix(b, []byte("RIFF")) || string(b[8:16]) != "WAVEfmt " || le.Uint32(b[16:]) != 16 || le.Uint16(b[20:]) != 1 ||
		le.Uint16(b[22:]) != 1 || le.Uint32(b[24:]) != hw.Rate || le.Uint16(b[34:]) != 16 || string(b[36:40]) != "data" || int(le.Uint32(b[40:])) != len(b)-44 {
		return errors.New("That is not a sound this can use.")
	}
	if len(b) > 44+2*hw.Rate*int(audio.Longest.Seconds()) {
		return fmt.Errorf("A sound can be up to %d seconds long.", int(audio.Longest.Seconds()))
	}
	return nil
}

func called(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	for len(name) > 60 {
		r := []rune(name)
		name = string(r[:len(r)-1])
	}
	return name
}

func (k *tunes) add(name string, b []byte) (string, error) {
	if err := sane(b); err != nil {
		return "", err
	}
	if name = called(name); name == "" {
		return "", errors.New("Give the sound a name.")
	}
	sum := sha256.Sum256(b)
	id := "own-" + hex.EncodeToString(sum[:5])
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, is := k.is[id]; !is && len(k.is) >= audio.Most {
		return "", fmt.Errorf("There are %d sounds already. Delete one first.", audio.Most)
	}
	if err := os.MkdirAll(k.dir, 0o755); err != nil {
		return "", err
	}
	if err := settings.Write(k.at(id+".wav"), b); err != nil {
		return "", err
	}
	k.is[id] = name
	return id, k.keep()
}

func (k *tunes) rename(id, name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if name = called(name); k.is[id] == "" || name == "" {
		return errors.New("Give the sound a name.")
	}
	k.is[id] = name
	return k.keep()
}

func (k *tunes) drop(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.is[id] == "" {
		return nil
	}
	delete(k.is, id)
	_ = os.Remove(k.at(id + ".wav"))
	return k.keep()
}

// sung keeps a sound, also one that was deleted before. It is on no device yet: see tuned.
func (p *Panel) sung(name string, b []byte) (string, error) {
	id, err := p.tunes.add(name, b)
	if err == nil {
		p.mu.Lock()
		p.kept.Hushed = slices.DeleteFunc(p.kept.Hushed, func(x string) bool { return x == id })
		p.keep()
		p.mu.Unlock()
	}
	return id, err
}

// tune gives a device the sounds it lacks, and takes away those that were deleted here.
func (p *Panel) tune(ctx context.Context, f Found, has map[string]string) {
	if has == nil {
		return
	}
	p.mu.Lock()
	gone := slices.Clone(p.kept.Hushed)
	p.mu.Unlock()
	send := func(t web.Tune) {
		if _, err := p.ask(ctx, f, http.MethodPost, "/api/sound", t); err != nil {
			slog.Warn("A sound did not reach a device", "sound", t.ID, "device", f.Name, "err", err)
		}
	}
	for _, s := range p.tunes.all() {
		t := web.Tune{ID: s.ID, Name: s.Name}
		if was, is := has[s.ID]; !is {
			if t.Wav = p.tunes.wav(s.ID); t.Wav == nil {
				continue
			}
		} else if was == s.Name {
			continue
		}
		send(t)
	}
	for _, id := range gone {
		if _, is := has[id]; is {
			send(web.Tune{ID: id})
		}
	}
}

// tuned brings every device up to date about them, and waits for that.
func (p *Panel) tuned(ctx context.Context) {
	p.mu.Lock()
	var all []Found
	for _, f := range p.known {
		all = append(all, f)
	}
	p.mu.Unlock()
	var wg sync.WaitGroup
	for _, f := range all {
		wg.Go(func() {
			b, err := p.ask(ctx, f, http.MethodGet, "/api/state", nil)
			var s web.State
			if err == nil && json.Unmarshal(b, &s) == nil {
				p.tune(ctx, f, s.Sounds)
			}
		})
	}
	wg.Wait()
}

// sounding is what the page asks for.
func (p *Panel) sounding(mux *http.ServeMux) {
	k := &p.tunes
	no := func(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusUnprocessableEntity) }
	take := func(w http.ResponseWriter, r *http.Request, most int64, q any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(q); err != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return false
		}
		return true
	}
	all := func(w http.ResponseWriter) { answer(w, map[string]any{"sounds": k.all()}) }
	mux.HandleFunc("GET /api/sounds", func(w http.ResponseWriter, _ *http.Request) { all(w) })
	// Any sound there is, to hear it on the page: with ?as=press a key goes down and up, with ?as=release only up.
	mux.HandleFunc("GET /api/sound/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		b, kind := k.wav(id), "audio/wav"
		if b == nil {
			var s []int16
			switch as := r.URL.Query().Get("as"); as {
			case settings.Press, settings.Swipe:
				s = p.shelf.Both(id)
			case settings.Theme:
				s = p.shelf.Taste(id)
			case settings.Release:
				down := r.URL.Query().Get("of")
				s = p.shelf.Release(id, down)
			}
			if s != nil {
				b = audio.Wav(s)
			} else {
				b, kind = p.shelf.File(id)
			}
		}
		if len(b) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	})
	mux.HandleFunc("POST /api/sounds", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Name string
			Wav  []byte
		}
		if !take(w, r, 9<<20, &q) {
			return
		}
		id, err := p.sung(q.Name, q.Wav)
		if err != nil {
			no(w, err)
			return
		}
		p.tuned(r.Context())
		answer(w, map[string]any{"id": id, "sounds": k.all()})
	})
	mux.HandleFunc("POST /api/sounds/{id}", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name string } // without one it goes
		if !take(w, r, 10000, &q) {
			return
		}
		id := r.PathValue("id")
		if q.Name != "" {
			if err := k.rename(id, q.Name); err != nil {
				no(w, err)
				return
			}
		} else {
			if set := p.library.needs(id); set != "" {
				no(w, fmt.Errorf("%s has it. Choose another sound there first.", set))
				return
			}
			if err := k.drop(id); err != nil {
				no(w, err)
				return
			}
			p.mu.Lock()
			if settings.OwnSound(id) && !slices.Contains(p.kept.Hushed, id) {
				p.kept.Hushed = append(p.kept.Hushed, id)
			}
			for key, v := range p.kept.House { // no house can ask for what is gone
				if v == id {
					delete(p.kept.House, key)
				}
			}
			p.keep()
			p.mu.Unlock()
		}
		p.tuned(r.Context())
		all(w)
	})
	mux.HandleFunc("POST /api/try/{id}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		}
		if !take(w, r, 1000, &q) {
			return
		}
		f, ok := p.device(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		if _, err := p.ask(r.Context(), f, http.MethodPost, "/api/try", q); err != nil {
			no(w, err)
		}
	})
}
