package panel

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/bruhautomation/openigor/internal/web"
)

// Adding a device takes one touch, also when it was in Home Assistant before. Home Assistant locks its line to
// a device with a key it makes. When it loses that, the device has to let go of it first. One this app was
// let in by before does so when asked; any other wants to see that somebody is there who may: the code on
// its screen, or a button held.

// own remembers what lets the app in, by what stays when a device leaves Home Assistant; p.mu is held.
func (p *Panel) own(all []Found) {
	more := false
	for _, f := range all {
		if k := p.kept.Keys[f.ID]; f.MAC != "" && k != "" && p.kept.Mine[f.MAC] != k {
			if p.kept.Mine == nil {
				p.kept.Mine = map[string]string{}
			}
			p.kept.Mine[f.MAC], more = k, true
		}
	}
	if more {
		p.keep()
	}
}

// stranger is a device that is not in Home Assistant, for ask: what lets the app in goes by its hardware address.
func (p *Panel) stranger(n New, code string) Found {
	f := Found{ID: "mac:" + n.ID, Name: n.Name, Address: n.Address, Code: code}
	p.mu.Lock()
	if k := p.kept.Mine[n.ID]; k != "" {
		p.kept.Keys[f.ID] = k
	}
	p.mu.Unlock()
	return f
}

// done forgets it under that name, and keeps what let the app in where it stays.
func (p *Panel) done(n New) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if k := p.kept.Keys["mac:"+n.ID]; k != "" {
		if p.kept.Mine == nil {
			p.kept.Mine = map[string]string{}
		}
		p.kept.Mine[n.ID] = k
	}
	delete(p.kept.Keys, "mac:"+n.ID)
	p.keep()
}

// asked is what adding still needs: a code, or a button held.
type asked struct {
	Needs string `json:"needs"`           // code or button
	State string `json:"state,omitempty"` // of the button
	Why   string `json:"why,omitempty"`
}

func (p *Panel) adding(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/add", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID, Room, Code string
			Held           bool // a button was held: it has forgotten its key
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1000)).Decode(&q) != nil || p.Add == nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		ctx := context.WithoutCancel(r.Context()) // half of it would be worse than none
		var err error
		if q.Held {
			err = p.afresh(ctx, q.ID, q.Room)
		} else if err = p.Add(ctx, q.ID, q.Room, false); errors.Is(err, ErrLocked) {
			var needs *asked
			if needs, err = p.unlock(ctx, q.ID, q.Code); err == nil && needs != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusLocked)
				_ = json.NewEncoder(w).Encode(needs)
				return
			}
			if err == nil {
				err = p.afresh(ctx, q.ID, q.Room)
			}
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
	// How far somebody is with the button.
	mux.HandleFunc("GET /api/mine/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, err := p.near(r.Context(), r.PathValue("id"))
		var m web.Mine
		if err == nil {
			var b []byte
			if b, err = p.ask(r.Context(), Found{ID: "?", Address: n.Address}, http.MethodGet, "/api/mine", nil); err == nil {
				err = json.Unmarshal(b, &m)
			}
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		answer(w, asked{Needs: m.How, State: m.State})
	})
	mux.HandleFunc("POST /api/key/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, ok := p.device(r.PathValue("id"))
		if !ok || p.Key == nil {
			http.NotFound(w, r)
			return
		}
		k, err := p.Key(r.Context(), f.Entry)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		answer(w, map[string]string{"key": k})
	})
}

func (p *Panel) near(ctx context.Context, id string) (New, error) {
	if p.New == nil {
		return New{}, errors.New("there is no Home Assistant to add it to")
	}
	all, _, err := p.New(ctx)
	if err != nil {
		return New{}, err
	}
	i := slices.IndexFunc(all, func(n New) bool { return n.ID == id })
	if i < 0 {
		return New{}, errors.New("it is not on the network any more, or it was added already")
	}
	return all[i], nil
}

// unlock has a device forget the key nobody has. It says what that still needs, if anything.
func (p *Panel) unlock(ctx context.Context, id, code string) (*asked, error) {
	n, err := p.near(ctx, id)
	if err != nil {
		return nil, err
	}
	defer p.done(n)
	if _, err = p.ask(ctx, p.stranger(n, code), http.MethodPost, "/api/forget", nil); err == nil {
		slog.Info("A device forgot its key, to be added again", "name", n.Name)
		return nil, nil
	}
	if !errors.Is(err, errClosed) {
		return nil, errors.New("this Igor is too old to be reset from here. Its key is asked for in Home Assistant, under Settings, Devices")
	}
	var m web.Mine
	b, err := p.ask(ctx, Found{ID: "?", Address: n.Address}, http.MethodPost, "/api/mine", nil)
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil {
		return nil, err
	}
	a := &asked{Needs: m.How, State: m.State}
	if code != "" {
		a.Why = "That is not the code on its screen."
	}
	return a, nil
}

// afresh adds a device that has just forgotten its key. It takes it a moment to be there again.
func (p *Panel) afresh(ctx context.Context, id, room string) (err error) {
	ctx, done := context.WithTimeout(ctx, 90*time.Second)
	defer done()
	for range 8 {
		select {
		case <-ctx.Done():
			return err
		case <-time.After(p.rest()):
		}
		if err = p.Add(ctx, id, room, true); err == nil {
			return nil
		}
	}
	return err
}

func (p *Panel) rest() time.Duration {
	if p.pause > 0 {
		return p.pause
	}
	return 4 * time.Second
}
