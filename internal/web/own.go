package web

import (
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"sync"

	"github.com/bruhautomation/igor/internal/face"
)

// Own is what a device does about faces and themes of the owner's own.
type Own interface {
	All() map[string]face.Item
	Pack(id string) (face.Pack, bool)
	Put(face.Pack) error
	Drop(id string) error
	// Draw is how one would look here, with a made-up home and no matter what is chosen. It is not kept.
	Draw(Picture) (*image.RGBA, error)
}

// Picture is what somebody wants to see: one that is sent along, or by its id one that is here.
type Picture struct {
	face.Pack
	Show string `json:"show"` // home, saver, night, weather, calendar
	At   string `json:"at"`   // the time on it, such as 10:08
	W    int    `json:"w"`    // the screen's own size when they are 0
	H    int    `json:"h"`
}

func (s *Server) owning(mux *http.ServeMux, only func(http.HandlerFunc) http.HandlerFunc) {
	var one sync.Mutex // they take memory
	take := func(w http.ResponseWriter, r *http.Request, q any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, face.MostBytes*3/2)).Decode(q); err != nil {
			http.Error(w, "That could not be read: "+err.Error(), http.StatusBadRequest)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /api/own", only(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.Own.All())
	}))
	mux.HandleFunc("GET /api/own/{id}", only(func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.Own.Pack(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(p)
	}))
	mux.HandleFunc("POST /api/own", only(func(w http.ResponseWriter, r *http.Request) {
		one.Lock()
		defer one.Unlock()
		var p face.Pack
		if !take(w, r, &p) {
			return
		}
		var err error
		if len(p.Doc) == 0 {
			err = s.Own.Drop(p.ID)
		} else {
			err = s.Own.Put(p)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		}
	}))
	mux.HandleFunc("POST /api/own/picture", only(func(w http.ResponseWriter, r *http.Request) {
		one.Lock()
		defer one.Unlock()
		var q Picture
		if !take(w, r, &q) {
			return
		}
		m, err := s.Own.Draw(q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, m)
	}))
}
