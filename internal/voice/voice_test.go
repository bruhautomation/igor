package voice

import (
	"testing"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/settings"
)

type still struct{}

func (still) Write(b []int16) (time.Time, error) { return time.Now(), nil }
func (still) Volume(float64) error               { return nil }
func (still) Close() error                       { return nil }

// A sentence that is for the device itself ends the turn, and nothing hangs.
func TestMine(t *testing.T) {
	said := ""
	e := &Engine{Set: settings.Memory(nil), Tell: func(State) {}, Mix: audio.New(still{}), Sat: &esphome.VoiceSatellite{}, Mine: func(s string) bool { said = s; return s == "call the kitchen" }}
	for text, after := range map[string]Phase{"call the kitchen": Idle, "what time is it": Thinking} {
		e.is.Phase = Listening
		done := make(chan bool)
		go func() {
			e.event(esphome.PipelineEvent{Type: api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_END, Data: map[string]string{"text": text}})
			done <- true
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("it hangs")
		}
		if e.State().Phase != after || said != text {
			t.Errorf("after %q it is %v", text, e.State().Phase)
		}
	}
}

// What is fed is heard on top of the room, once, and never wraps around when it is loud.
func TestFeed(t *testing.T) {
	var e Engine
	e.Feed([]int16{100, 32000, -32000})
	b := []int16{1, 2000}
	e.feed(b)
	if b[0] != 101 || b[1] != 32767 {
		t.Error(b)
	}
	b = []int16{-2000, 7}
	e.feed(b)
	if b[0] != -32768 || b[1] != 7 {
		t.Error(b)
	}
	e.feed(b)
	if b[1] != 7 {
		t.Error("it is heard twice")
	}
}

func TestScore(t *testing.T) {
	near, far, deaf := past{}, past{}, past{}
	for i := range 200 {
		word := i >= 150
		pick := func(room, voice float64) float64 {
			if word {
				return voice
			}
			return room
		}
		near.add(pick(40, 4000))
		far.add(pick(40, 500))
		deaf.add(pick(4, 400)) // as near, with a microphone a tenth as sensitive
	}
	if near.score() < far.score()+10 {
		t.Errorf("near %v, far %v", near.score(), far.score())
	}
	if d := near.score() - deaf.score(); d > 3 || d < -3 {
		t.Errorf("the microphone's sensitivity counts: %v", d)
	}
}
