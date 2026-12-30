package web

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Words is what a device does about wake words of the owner's own.
type Words interface {
	Record(ctx context.Context, say string, long time.Duration) ([]int16, error)
	Learn(id string, config, model []byte) error
	Forget(id string) error
	Own() map[string]string
}

// Taught is a wake word on its way to a device.
type Taught struct {
	ID     string          `json:"id"`
	Config json.RawMessage `json:"config,omitempty"` // how to use the model
	Model  []byte          `json:"model,omitempty"`  // nothing drops the word
}

func (s *Server) teaching(mux *http.ServeMux, only func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/record", only(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Say     string
			Seconds float64
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10000)).Decode(&q); err != nil || q.Seconds < 1 || q.Seconds > 30 || len(q.Say) > 200 {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		b, err := s.Words.Record(r.Context(), q.Say, time.Duration(q.Seconds*float64(time.Second)))
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(Wav(b))
	}))
	mux.HandleFunc("POST /api/word", only(func(w http.ResponseWriter, r *http.Request) {
		var q Taught
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&q); err != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		var err error
		if len(q.Model) == 0 {
			err = s.Words.Forget(q.ID)
		} else {
			err = s.Words.Learn(q.ID, q.Config, q.Model)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}))
}

// Wav is a recording from the microphone as a file.
func Wav(s []int16) []byte {
	var b bytes.Buffer
	n := uint32(2 * len(s))
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, n+36)
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, struct {
		Size           uint32
		Kind, Channels uint16
		Rate, Bytes    uint32
		Block, Bits    uint16
	}{16, 1, 1, hw.MicRate, 2 * hw.MicRate, 2, 16})
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, n)
	_ = binary.Write(&b, binary.LittleEndian, s)
	return b.Bytes()
}
