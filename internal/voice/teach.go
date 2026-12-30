package voice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Wake words of the owner's own: recording what they are trained from, and taking in what came of it.

// take is a recording under way.
type take struct {
	s    []int16
	want int
	from time.Time
	done chan struct{}
}

var errStopped = errors.New("somebody stopped it on the device")

// Record writes down what the microphone hears for a while: 16-bit samples at its rate, without the
// speaker's own sound. The device always shows and sounds it, so that nobody is recorded unawares.
func (e *Engine) Record(ctx context.Context, say string, long time.Duration) ([]int16, error) {
	if e.Set.Is("voice.mute") {
		return nil, errors.New("its microphone is off")
	}
	if e.Alarm() || e.Taken != nil && e.Taken() {
		return nil, errors.New("it is in the middle of something")
	}
	const bell = 450 * time.Millisecond // the chime is not part of it
	t := &take{want: int(long.Seconds() * hw.MicRate), from: time.Now().Add(bell), done: make(chan struct{})}
	e.mu.Lock()
	if e.is.Phase != Idle || e.take != nil {
		e.mu.Unlock()
		return nil, errors.New("it is in the middle of something")
	}
	e.take = t
	e.mu.Unlock()
	e.Tell(State{Phase: Listening, Say: say})
	e.Mix.Effect(audio.Heard)
	var err error
	select {
	case <-t.done:
		if len(t.s) < t.want {
			return nil, errStopped
		}
	case <-ctx.Done():
		err = ctx.Err()
	case <-time.After(long + 4*time.Second):
		err = errors.New("its microphone gives nothing")
	}
	e.mu.Lock()
	if e.take == t {
		e.take = nil
	}
	is := e.is
	e.mu.Unlock()
	e.Tell(is)
	return t.s, err
}

// taking gives a recording its next piece; true while there is one. e.mu is held.
func (e *Engine) taking(in []int16) bool {
	t := e.take
	if t == nil {
		return false
	}
	if time.Now().After(t.from) {
		if t.s = append(t.s, in...); len(t.s) >= t.want {
			e.take = nil
			close(t.done)
		}
	}
	return true
}

var wordID = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,39}$`)

// Learn takes in a wake word: how to use it and its model. They are tried before they are kept.
func (e *Engine) Learn(id string, config, model []byte) error {
	if !wordID.MatchString(id) || id == "stop" {
		return errors.New("a wake word cannot have that name")
	}
	for _, w := range Words(e.dirs[:len(e.dirs)-1]...) {
		if w.ID == id {
			return errors.New("it has a wake word of that name already")
		}
	}
	own := e.dirs[len(e.dirs)-1]
	if err := Try(own, id, config, model); err != nil {
		return err
	}
	if err := os.MkdirAll(own, 0o700); err != nil {
		return err
	}
	if err := settings.Write(filepath.Join(own, id+".tflite"), model); err != nil {
		return err
	}
	if err := settings.Write(filepath.Join(own, id+".json"), config); err != nil {
		return err
	}
	e.know()
	return nil
}

// Try says whether a model can be used. It writes for a moment into a folder of its own in dir: there may be no
// other place to.
func Try(dir, id string, config, model []byte) (err error) {
	wrong := errors.New("this is not a model for a wake word, or not one of the right kind")
	defer func() {
		if recover() != nil {
			err = wrong
		}
	}()
	if !json.Valid(config) {
		return errors.New("the file that says how to use the model cannot be read")
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dir, err = os.MkdirTemp(dir, ".try")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for k, b := range map[string][]byte{id + ".json": config, id + ".tflite": model} {
		if err := os.WriteFile(filepath.Join(dir, k), b, 0o600); err != nil {
			return err
		}
	}
	w := Words(dir)
	if len(w) != 1 || w[0].Heard("normal", make([]int16, hw.MicRate)) < 0 {
		return wrong
	}
	return nil
}

// Forget drops a wake word that was taken in. Where it was in use, the first there is takes its place.
func (e *Engine) Forget(id string) error {
	if _, is := e.Own()[id]; !is {
		return nil
	}
	own := e.dirs[len(e.dirs)-1]
	if err := errors.Join(os.Remove(filepath.Join(own, id+".json")), os.Remove(filepath.Join(own, id+".tflite"))); err != nil {
		return err
	}
	e.know()
	if e.Set.Str("voice.word2") == id {
		_ = e.Set.Set("voice.word2", "")
	}
	if e.Set.Str("voice.word") == id {
		_ = e.Set.Set("voice.word", e.Set.Default("voice.word"))
	}
	return nil
}

// Own are the wake words that were taken in, each with what tells one version of it from another.
func (e *Engine) Own() map[string]string {
	out := map[string]string{}
	for _, w := range Words(e.dirs[len(e.dirs)-1]) {
		a, _ := os.ReadFile(w.path)
		b, _ := os.ReadFile(w.path[:len(w.path)-len(".tflite")] + ".json")
		out[w.ID] = Sum(b, a)
	}
	return out
}

// Sum tells one version of a model from another.
func Sum(config, model []byte) string {
	h := sha256.New()
	h.Write(config)
	h.Write([]byte{0})
	h.Write(model)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// know looks what wake words there are, and offers them.
func (e *Engine) know() {
	words := Words(e.dirs...)
	var o []settings.Option
	var all []esphome.WakeWord
	for _, w := range words {
		o = append(o, settings.Option{Value: w.ID, Name: w.Phrase})
		all = append(all, esphome.WakeWord{ID: w.ID, Phrase: w.Phrase, TrainedLanguages: []string{"en"}})
	}
	e.Set.Offer("voice.word", o)
	e.Set.Offer("voice.word2", append([]settings.Option{{Value: "", Name: "None"}}, o...))
	e.Sat.AvailableWakeWords = all
	e.mu.Lock()
	e.words, e.remake = words, true
	e.mu.Unlock()
}
