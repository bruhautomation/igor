package web

import (
	"encoding/json"
	"net/http"
)

// Sounds is what a device does about sounds of the owner's own.
type Sounds interface {
	Own() map[string]string // their names
	Learn(id, name string, wav []byte) error
	Forget(id string) error
	Try(id, kind string) error // plays any sound once
}

// Tune is a sound on its way to a device.
type Tune struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"` // nothing drops the sound
	Wav  []byte `json:"wav,omitempty"`  // nothing changes only the name
}

func (s *Server) sounding(mux *http.ServeMux, only func(http.HandlerFunc) http.HandlerFunc) {
	take := func(w http.ResponseWriter, r *http.Request, most int64, q any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(q); err != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return false
		}
		return true
	}
	mux.HandleFunc("POST /api/sound", only(func(w http.ResponseWriter, r *http.Request) {
		var q Tune
		if !take(w, r, 9<<20, &q) {
			return
		}
		err := error(nil)
		if q.Name == "" {
			err = s.Sounds.Forget(q.ID)
		} else {
			err = s.Sounds.Learn(q.ID, q.Name, q.Wav)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}))
	mux.HandleFunc("POST /api/try", only(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ ID, Kind string }
		if !take(w, r, 1000, &q) {
			return
		}
		if err := s.Sounds.Try(q.ID, q.Kind); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
		}
	}))
}
