package panel

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/voice"
	"github.com/bruhautomation/openigor/internal/web"
)

// Wake words of the owner's own. The devices record people saying the phrase, a computer in the house that runs
// tools/trainer.py makes a model from that, and every device gets the model. All of it stays in the house.

// taught is one of them, as it is kept: a folder with this in word.json, the takes, and the model.
type taught struct {
	ID     string    `json:"id"`
	Phrase string    `json:"phrase"`
	Job    *job      `json:"job,omitempty"`
	Made   time.Time `json:"made,omitzero"` // when the model came
}

// job is a training.
type job struct {
	Is    string    `json:"is"` // waiting, training, failed
	Said  string    `json:"said,omitempty"`
	By    string    `json:"by,omitempty"` // the computer
	Began time.Time `json:"began"`
	Heard time.Time `json:"heard,omitzero"` // from that computer, last
}

// words keeps them.
type words struct {
	dir     string
	mu      sync.Mutex
	is      map[string]*taught
	scores  map[string]score
	trainer struct {
		name string
		at   time.Time
	}
	recording map[string]bool // devices that record now
}

type score struct {
	Sum   string `json:"-"`
	Heard int    `json:"heard"`
	Of    int    `json:"of"`
	False int    `json:"false"` // heard in what is not the phrase
	Other int    `json:"other"`
}

var takeName = regexp.MustCompile(`^(phrase|other)/[0-9a-z-]{1,80}\.wav$`)

func (k *words) open(dir string) error {
	k.dir, k.is, k.scores, k.recording = dir, map[string]*taught{}, map[string]score{}, map[string]bool{}
	all, _ := filepath.Glob(filepath.Join(dir, "*", "word.json"))
	var bad error
	for _, p := range all {
		w := &taught{}
		b, err := os.ReadFile(p)
		if err == nil {
			err = json.Unmarshal(b, w)
		}
		if err != nil || w.ID != filepath.Base(filepath.Dir(p)) {
			bad = fmt.Errorf("%s cannot be read", p)
			continue
		}
		k.is[w.ID] = w
	}
	return bad
}

func (k *words) at(id string, more ...string) string {
	return filepath.Join(append([]string{k.dir, id}, more...)...)
}

// keep has k.mu.
func (k *words) keep(w *taught) error {
	b, _ := json.Marshal(w)
	return settings.Write(k.at(w.ID, "word.json"), b)
}

// takes are the recordings of a word, of the phrase or of what is not it.
func (k *words) takes(id, kind string) []string {
	all, _ := filepath.Glob(k.at(id, kind, "*.wav"))
	for i, p := range all {
		all[i] = kind + "/" + filepath.Base(p)
	}
	slices.Sort(all)
	return all
}

func (k *words) model(id string) (config, model []byte) {
	config, _ = os.ReadFile(k.at(id, "model.json"))
	model, _ = os.ReadFile(k.at(id, "model.tflite"))
	return
}

// named makes a phrase the name of its files.
func named(phrase string) string {
	s := strings.Map(func(r rune) rune {
		if r = unicode.ToLower(r); r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		} else if unicode.IsSpace(r) || r == '-' || r == '_' {
			return '_'
		}
		return -1
	}, phrase)
	return strings.Trim(s[:min(len(s), 40)], "_")
}

func (k *words) add(phrase string) (string, error) {
	phrase = strings.Join(strings.Fields(phrase), " ")
	id := named(phrase)
	if len(id) < 4 || len(phrase) > 60 {
		return "", errors.New("Write the phrase as it is said, in plain letters, such as: Hey Igor.")
	}
	if slices.Contains([]string{"alexa", "hey_igor", "hey_jarvis", "hey_mycroft", "okay_nabu", "stop"}, id) {
		return "", errors.New("Every device has that wake word already.")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.is[id] != nil {
		return id, nil
	}
	for _, d := range []string{"phrase", "other"} {
		if err := os.MkdirAll(k.at(id, d), 0o700); err != nil {
			return "", err
		}
	}
	w := &taught{ID: id, Phrase: phrase}
	if err := k.keep(w); err != nil {
		return "", err
	}
	k.is[id] = w
	return id, nil
}

// loud says whether somebody can be heard in a recording: something in it stands out of the room.
func loud(b []byte) error {
	if len(b) < 44+2*hw.MicRate/2 || string(b[:4]) != "RIFF" {
		return errors.New("The recording is empty.")
	}
	var all []float64
	top := 0
	for b = b[44:]; len(b) >= 640; b = b[640:] {
		sum := 0.
		for i := 0; i < 640; i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(b[i:])))
			sum += v * v
			if math.Abs(v) > 32700 {
				top++
			}
		}
		all = append(all, math.Sqrt(sum/320))
	}
	slices.Sort(all)
	if all[len(all)*95/100] < 60 || all[len(all)*95/100] < 2.5*(all[len(all)/5]+1) {
		return errors.New("Nobody could be heard.")
	}
	if top > 200 {
		return errors.New("That was too loud. Speak from a little farther away.")
	}
	return nil
}

// learned keeps a model for a word, once it proves to be one.
func (k *words) learned(id string, config, model []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	w := k.is[id]
	if w == nil {
		return errors.New("There is no such wake word.")
	}
	// The devices show the phrase as it was written here, whatever the training called it.
	var c map[string]any
	if json.Unmarshal(config, &c) != nil || c == nil {
		return errors.New("The .json file cannot be read.")
	}
	c["wake_word"] = w.Phrase
	config, _ = json.MarshalIndent(c, "", "  ")
	if err := voice.Try(k.dir, id, config, model); err != nil {
		return err
	}
	if err := errors.Join(settings.Write(k.at(id, "model.tflite"), model), settings.Write(k.at(id, "model.json"), config)); err != nil {
		return err
	}
	w.Made, w.Job = time.Now(), nil
	return k.keep(w)
}

// heard tries the model on the recordings with the code that listens on the devices.
func (k *words) heard(id string) *score {
	config, model := k.model(id)
	if len(model) == 0 {
		return nil
	}
	yes, no := k.takes(id, "phrase"), k.takes(id, "other")
	sum := fmt.Sprint(voice.Sum(config, model), yes, no)
	k.mu.Lock()
	was, ok := k.scores[id]
	k.mu.Unlock()
	if ok && was.Sum == sum {
		return &was
	}
	dir, err := os.MkdirTemp(k.dir, ".try")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	_ = os.WriteFile(filepath.Join(dir, id+".json"), config, 0o600)
	_ = os.WriteFile(filepath.Join(dir, id+".tflite"), model, 0o600)
	w := voice.Words(dir)
	if len(w) != 1 {
		return nil
	}
	is := score{Sum: sum, Of: len(yes), Other: len(no)}
	var n [2]int
	var mu sync.Mutex
	var wg sync.WaitGroup
	gate := make(chan struct{}, 3)
	for i, list := range [][]string{yes, no} {
		for _, t := range list {
			wg.Go(func() {
				gate <- struct{}{}
				defer func() { <-gate }()
				b, err := os.ReadFile(k.at(id, filepath.FromSlash(t)))
				if err != nil || len(b) < 44 {
					return
				}
				// Some quiet goes before and after, as in a room.
				s := make([]int16, hw.MicRate, hw.MicRate*5)
				for b = b[44:]; len(b) >= 2; b = b[2:] {
					s = append(s, int16(binary.LittleEndian.Uint16(b)))
				}
				if w[0].Heard("normal", append(s, make([]int16, hw.MicRate/2)...)) > 0 {
					mu.Lock()
					n[i]++
					mu.Unlock()
				}
			})
		}
	}
	wg.Wait()
	is.Heard, is.False = n[0], n[1]
	k.mu.Lock()
	k.scores[id] = is
	k.mu.Unlock()
	return &is
}

// share gives a device the wake words it lacks, and takes away those that were deleted here.
func (p *Panel) share(ctx context.Context, f Found, s *web.State) {
	if s.Words == nil {
		return
	}
	p.mu.Lock()
	gone := slices.Clone(p.kept.Gone)
	p.mu.Unlock()
	p.words.mu.Lock()
	var ids []string
	for id := range p.words.is {
		ids = append(ids, id)
	}
	p.words.mu.Unlock()
	send := func(t web.Taught) {
		if _, err := p.ask(ctx, f, http.MethodPost, "/api/word", t); err != nil {
			slog.Warn("A wake word did not reach a device", "word", t.ID, "device", f.Name, "err", err)
		}
	}
	for _, id := range ids {
		if c, m := p.words.model(id); len(m) > 0 && s.Words[id] != voice.Sum(tight(c), m) {
			send(web.Taught{ID: id, Config: c, Model: m})
		}
	}
	for _, id := range gone {
		if _, has := s.Words[id]; has && !slices.Contains(ids, id) {
			send(web.Taught{ID: id})
		}
	}
}

// tight is JSON as it arrives on the other side, where a message inside another loses its blanks.
func tight(b []byte) []byte {
	var o bytes.Buffer
	if json.Compact(&o, b) != nil {
		return b
	}
	return o.Bytes()
}

func (p *Panel) soon() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

// wording is what the page asks for.
func (p *Panel) wording(mux *http.ServeMux) {
	k := &p.words
	no := func(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusUnprocessableEntity) }
	take := func(w http.ResponseWriter, r *http.Request, most int64, q any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(q); err != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return false
		}
		return true
	}
	known := func(w http.ResponseWriter, r *http.Request) (id string, ok bool) {
		id = r.PathValue("word")
		k.mu.Lock()
		ok = k.is[id] != nil
		k.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
		}
		return
	}
	mux.HandleFunc("GET /api/words", func(w http.ResponseWriter, _ *http.Request) {
		type shown struct {
			taught
			Takes []string `json:"takes"`
			Other []string `json:"other"`
			Model bool     `json:"model"`
			Score *score   `json:"score,omitempty"`
		}
		out := struct {
			Words   []shown `json:"words"`
			Trainer string  `json:"trainer"` // the computer that is ready to train, or ""
			Key     string  `json:"key"`
			Port    int     `json:"port"`
		}{Words: []shown{}, Port: PagesPort}
		p.mu.Lock()
		out.Key = p.kept.Trainer
		p.mu.Unlock()
		k.mu.Lock()
		if time.Since(k.trainer.at) < 40*time.Second {
			out.Trainer = k.trainer.name
		}
		var all []taught
		for _, x := range k.is {
			c := *x
			if x.Job != nil {
				j := *x.Job
				if j.Is == "training" && time.Since(j.Heard) > 5*time.Minute {
					j.Said = "Nothing was heard from " + j.By + " for a while. It goes on when that computer is back."
				}
				c.Job = &j
			}
			all = append(all, c)
		}
		k.mu.Unlock()
		slices.SortFunc(all, func(a, b taught) int { return cmp.Compare(a.Phrase, b.Phrase) })
		for _, x := range all {
			_, m := k.model(x.ID)
			out.Words = append(out.Words, shown{x, append([]string{}, k.takes(x.ID, "phrase")...), append([]string{}, k.takes(x.ID, "other")...), len(m) > 0, k.heard(x.ID)})
		}
		answer(w, out)
	})
	mux.HandleFunc("POST /api/words", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Phrase string }
		if !take(w, r, 10000, &q) {
			return
		}
		id, err := k.add(q.Phrase)
		if err != nil {
			no(w, err)
			return
		}
		p.mu.Lock()
		p.kept.Gone = slices.DeleteFunc(p.kept.Gone, func(g string) bool { return g == id })
		p.keep()
		p.mu.Unlock()
		answer(w, map[string]string{"id": id})
	})
	mux.HandleFunc("POST /api/words/{word}/delete", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		if !ok {
			return
		}
		k.mu.Lock()
		delete(k.is, id)
		err := os.RemoveAll(k.at(id))
		k.mu.Unlock()
		p.mu.Lock()
		if !slices.Contains(p.kept.Gone, id) {
			p.kept.Gone = append(p.kept.Gone, id)
		}
		p.keep()
		p.mu.Unlock()
		p.soon()
		if err != nil {
			no(w, err)
		}
	})
	// One take: the device asks for the phrase and records, and this keeps it if somebody spoke.
	mux.HandleFunc("POST /api/words/{word}/record", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		var q struct {
			Device string
			Other  bool // anything but the phrase
		}
		if !ok || !take(w, r, 10000, &q) {
			return
		}
		f, ok := p.device(q.Device)
		if !ok {
			http.NotFound(w, r)
			return
		}
		k.mu.Lock()
		say := k.is[id].Phrase
		busy := k.recording[f.ID]
		k.recording[f.ID] = true
		k.mu.Unlock()
		if busy {
			no(w, errors.New(f.Name+" is recording already."))
			return
		}
		defer func() { k.mu.Lock(); delete(k.recording, f.ID); k.mu.Unlock() }()
		kind, long := "phrase", 3.
		if q.Other {
			kind, long, say = "other", 12, "Talk about anything, but do not say “"+say+"”"
		}
		b, err := p.record(r.Context(), f, say, long)
		if err != nil {
			no(w, fmt.Errorf("%s: %w", f.Name, err))
			return
		}
		if err = loud(b); err != nil {
			no(w, err)
			return
		}
		name := kind + "/" + strings.ReplaceAll(time.Now().UTC().Format("20060102-150405.000"), ".", "-") + "-" + cmp.Or(strings.ReplaceAll(named(f.Name), "_", "-"), "device") + ".wav"
		if err = settings.Write(k.at(id, filepath.FromSlash(name)), b); err != nil {
			no(w, err)
			return
		}
		answer(w, map[string]string{"take": name})
	})
	mux.HandleFunc("GET /api/words/{word}/take", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		if !ok {
			return
		}
		t := r.URL.Query().Get("take")
		b, err := os.ReadFile(k.at(id, filepath.FromSlash(t)))
		if !takeName.MatchString(t) || err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	})
	mux.HandleFunc("POST /api/words/{word}/drop", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		var q struct{ Take string }
		if !ok || !take(w, r, 10000, &q) {
			return
		}
		if !takeName.MatchString(q.Take) {
			http.NotFound(w, r)
			return
		}
		if err := os.Remove(k.at(id, filepath.FromSlash(q.Take))); err != nil && !errors.Is(err, os.ErrNotExist) {
			no(w, err)
		}
	})
	mux.HandleFunc("POST /api/words/{word}/model", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		var q struct {
			Config json.RawMessage
			Model  []byte
		}
		if !ok || !take(w, r, 6<<20, &q) {
			return
		}
		if err := k.learned(id, q.Config, q.Model); err != nil {
			no(w, err)
			return
		}
		p.soon()
	})
	mux.HandleFunc("POST /api/words/{word}/train", func(w http.ResponseWriter, r *http.Request) {
		id, ok := known(w, r)
		var q struct{ Stop bool }
		if !ok || !take(w, r, 10000, &q) {
			return
		}
		n := len(k.takes(id, "phrase"))
		k.mu.Lock()
		defer k.mu.Unlock()
		x := k.is[id]
		if x == nil {
			http.NotFound(w, r)
			return
		}
		if q.Stop {
			x.Job = nil
		} else if n > 0 && n < 5 {
			no(w, errors.New("Record the phrase at least five times, or not at all."))
			return
		} else {
			x.Job = &job{Is: "waiting", Began: time.Now()}
		}
		if err := k.keep(x); err != nil {
			no(w, err)
		}
	})
}

// record has a device do so. It takes as long as it takes, so it does not go through the hurried client.
func (p *Panel) record(ctx context.Context, f Found, say string, seconds float64) ([]byte, error) {
	if _, err := p.state(ctx, f); err != nil { // and lets the panel in, if it was not
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"say": say, "seconds": seconds})
	ctx, done := context.WithTimeout(ctx, time.Duration(seconds+10)*time.Second)
	defer done()
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+f.Address+"/api/record", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	q.Header.Set("X-Igor", "1")
	p.mu.Lock()
	q.AddCookie(&http.Cookie{Name: "igor", Value: p.kept.Keys[f.ID]})
	p.mu.Unlock()
	resp, err := p.slow.Do(q)
	if err != nil {
		return nil, errors.New("it stopped answering")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, errors.New("it stopped answering")
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("it has to be updated before it can record")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(b[:min(len(b), 200)])))
	}
	return b, nil
}

// Trainer is the door for the computer that trains: tools/trainer.py, with the key the page shows.
func (p *Panel) Trainer() http.Handler {
	k := &p.words
	mux := http.NewServeMux()
	job_ := func(f func(w http.ResponseWriter, r *http.Request, x *taught)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			k.mu.Lock()
			defer k.mu.Unlock()
			x := k.is[r.PathValue("word")]
			if x == nil || x.Job == nil || x.Job.Is == "failed" {
				http.Error(w, "It was stopped.", http.StatusGone)
				return
			}
			f(w, r, x)
		}
	}
	mux.HandleFunc("GET /train/next", func(w http.ResponseWriter, r *http.Request) {
		name := []rune(strings.Join(strings.Fields(r.URL.Query().Get("name")), " "))
		k.mu.Lock()
		defer k.mu.Unlock()
		k.trainer.name, k.trainer.at = cmp.Or(string(name[:min(len(name), 40)]), "A computer"), time.Now()
		var next *taught
		for _, x := range k.is {
			if x.Job != nil && x.Job.Is != "failed" && (next == nil || x.Job.Began.Before(next.Job.Began)) {
				next = x
			}
		}
		if next == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		answer(w, map[string]string{"id": next.ID, "phrase": next.Phrase})
	})
	mux.HandleFunc("GET /train/{word}/takes.zip", job_(func(w http.ResponseWriter, _ *http.Request, x *taught) {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		var held []string
		for _, kind := range []string{"phrase", "other"} {
			for i, t := range k.takes(x.ID, kind) {
				s, err := os.ReadFile(k.at(x.ID, filepath.FromSlash(t)))
				if err != nil {
					continue
				}
				if f, err := z.Create(t); err == nil {
					_, _ = f.Write(s)
				}
				if kind == "phrase" && i%5 == 4 { // kept from the training, to try the model on
					held = append(held, strings.TrimPrefix(t, "phrase/"))
				}
			}
		}
		if f, err := z.Create("phrase/HELDOUT.txt"); err == nil {
			_, _ = io.WriteString(f, strings.Join(held, "\n")+"\n")
		}
		_ = z.Close()
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(b.Bytes())
	}))
	mux.HandleFunc("POST /train/{word}/said", job_(func(w http.ResponseWriter, r *http.Request, x *taught) {
		var q struct {
			Said   string
			Failed bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 10000)).Decode(&q) != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		k.trainer.at = time.Now()
		was := x.Job.Is
		x.Job.Is, x.Job.By, x.Job.Heard = "training", k.trainer.name, time.Now()
		if s := []rune(q.Said); len(s) > 0 {
			x.Job.Said = string(s[:min(len(s), 300)])
		}
		if q.Failed {
			x.Job.Is = "failed"
		}
		if was != x.Job.Is {
			_ = k.keep(x)
		}
	}))
	mux.HandleFunc("POST /train/{word}/model", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Config json.RawMessage
			Model  []byte
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 6<<20)).Decode(&q) != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		if err := k.learned(r.PathValue("word"), q.Config, q.Model); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		slog.Info("A new wake word was trained", "word", r.PathValue("word"))
		p.soon()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		key := p.kept.Trainer
		p.mu.Unlock()
		is, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		a, b := sha256.Sum256([]byte(is)), sha256.Sum256([]byte(key))
		if key == "" || subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
			http.Error(w, "The key is missing or wrong. The Igor page shows it, under Wake words.", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func secret() (string, error) {
	b := make([]byte, 20)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
