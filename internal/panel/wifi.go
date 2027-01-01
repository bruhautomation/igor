package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
)

// wifi passes on what is asked about a device's Wi-Fi. What is in it is the device's to judge.
func (p *Panel) wifi(w http.ResponseWriter, r *http.Request) {
	f, ok := p.device(r.PathValue("id"))
	what := r.PathValue("what")
	if !ok || what != "" && !slices.Contains([]string{"look", "again", "join"}, what) {
		http.NotFound(w, r)
		return
	}
	path, body := "/api/wifi", any(nil)
	if what != "" {
		path += "/" + what
	}
	if what == "join" {
		var c struct{ Name, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		body = c
	}
	b, err := p.ask(r.Context(), f, r.Method, path, body)
	var no refused
	if errors.As(err, &no) { // in its own words
		http.Error(w, string(no), http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "The device was not reached: "+err.Error()+".", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
