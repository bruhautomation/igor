package voice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/settings"
)

const shipped = "../../base/models"

type steady struct{}

func (steady) Read(b []int16) (time.Time, error) {
	time.Sleep(time.Millisecond)
	for i := range b {
		b[i] = int16(100 * (i%2*2 - 1))
	}
	return time.Now(), nil
}
func (steady) Close() error { return nil }

func engine(t *testing.T) (*Engine, string) {
	own := t.TempDir()
	e := &Engine{Set: settings.Memory(nil), Tell: func(State) {}, Alarm: func() bool { return false }, Mix: audio.New(still{}), Sat: &esphome.VoiceSatellite{}}
	e.Setup(shipped, own)
	return e, own
}

func has(e *Engine, id string) bool {
	for _, d := range e.Set.Defs() {
		if d.Key == "voice.word" {
			for _, o := range d.Options {
				if o.Value == id {
					return true
				}
			}
		}
	}
	return false
}

func TestLearn(t *testing.T) {
	e, own := engine(t)
	c, _ := os.ReadFile(filepath.Join(shipped, "hey_jarvis.json"))
	m, err := os.ReadFile(filepath.Join(shipped, "hey_jarvis.tflite"))
	if err != nil {
		t.Fatal(err)
	}
	for id, model := range map[string][]byte{"hey_jarvis": m, "stop": m, "../up": m, "": m, "junk": []byte("nothing of the kind"), "cut": m[:len(m)/2]} {
		if e.Learn(id, c, model) == nil {
			t.Errorf("it took %q", id)
		}
	}
	if left, _ := os.ReadDir(own); len(left) != 0 {
		t.Error("something of what was refused stayed:", left)
	}
	if err := e.Learn("hey_house", c, m); err != nil {
		t.Fatal(err)
	}
	if !has(e, "hey_house") || len(e.Sat.AvailableWakeWords) != 6 || e.Own()["hey_house"] != Sum(c, m) {
		t.Error("it is not offered", e.Own())
	}
	_ = e.Set.Set("voice.word", "hey_house")
	_ = e.Set.Set("voice.word2", "hey_house")
	if err := e.Forget("hey_igor"); err != nil || !has(e, "hey_igor") {
		t.Error("what came with the device can be dropped", err)
	}
	if err := e.Forget("hey_house"); err != nil {
		t.Fatal(err)
	}
	if has(e, "hey_house") || e.Set.Str("voice.word") != "hey_igor" || e.Set.Str("voice.word2") != "" || len(e.Own()) != 0 {
		t.Error("it is not gone", e.Set.Str("voice.word"), e.Set.Str("voice.word2"))
	}
}

func TestRecord(t *testing.T) {
	e, _ := engine(t)
	said := make(chan State, 9)
	e.Tell = func(s State) { said <- s }
	ctx, done := context.WithCancel(context.Background())
	defer done()
	go e.Run(ctx, steady{})
	b, err := e.Record(ctx, "Hey house", time.Second)
	if err != nil || len(b) != 16000 {
		t.Fatal(len(b), err)
	}
	if a, z := <-said, <-said; a.Say != "Hey house" || a.Phase != Listening || z.Phase != Idle || z.Say != "" {
		t.Error("the screen was told", a, z)
	}
	// Somebody at the device can stop it.
	time.AfterFunc(700*time.Millisecond, e.Cancel)
	if _, err = e.Record(ctx, "Hey house", 20*time.Second); err != errStopped {
		t.Error(err)
	}
	_ = e.Set.Set("voice.mute", true)
	if _, err = e.Record(ctx, "Hey house", time.Second); err == nil {
		t.Error("it records although the microphone is off")
	}
}
