package panel

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
	"github.com/bruhautomation/igor/skills/customize-igor/references"
)

// Faces, themes and sets of sounds for another app that manages the house: what the gallery has, what a device has,
// and a way to change it. The devices judge what is in them; this finds the files and passes things on.

// shelves are the kinds of things in the gallery: their folder, and the file that says what one is.
var shelves = map[string][2]string{"face": {"faces", "face.json"}, "theme": {"themes", "theme.json"}, "sounds": {"sounds", "sounds.json"}, "panel": {"panels", "panel.yaml"}}

// drawn is a face or a theme on its way from another app. Its files stay here: Like says whose they are.
type drawn struct {
	Kind string          `json:"kind"`
	ID   string          `json:"id"`
	Doc  json.RawMessage `json:"doc"`
	Like string          `json:"like"` // one of the gallery, or one that is on the device: its files, and without doc all of it
	Gone bool            `json:"gone"` // takes it away
	Show string          `json:"show"`
	At   string          `json:"at"`
	W    int             `json:"w"`
	H    int             `json:"h"`
}

var errLike = errors.New("there is nothing like that in the gallery or on the device")

// held is a face or a theme as a device has it.
func (p *Panel) held(ctx context.Context, f Found, id string) (k face.Pack, err error) {
	if !settings.OwnFace(id) {
		return k, errLike
	}
	b, err := p.ask(ctx, f, http.MethodGet, "/api/own/"+id, nil)
	if err == nil {
		err = json.Unmarshal(b, &k)
	}
	return k, err
}

func (p *Panel) packed(ctx context.Context, f Found, q drawn) (face.Pack, error) {
	k := face.Pack{Kind: q.Kind, ID: q.ID, Doc: q.Doc}
	if !settings.OwnFace(q.ID) {
		return k, errors.New("its id has to be own- and then small letters, numbers and dashes")
	}
	if k.Kind == "sounds" {
		return k, errors.New("sounds are in the library: see /api/library")
	}
	files := map[string][]byte{}
	if settings.OwnFace(q.Like) {
		was, err := p.held(ctx, f, q.Like)
		if err != nil { // one that is in the library, and not on this device
			if was, err = p.library.pack(q.Like, ""); err != nil {
				return k, errLike
			}
		}
		if k.Kind = was.Kind; len(k.Doc) == 0 {
			k.Doc = was.Doc
		}
		files = was.Files
	} else if q.Like != "" {
		was, err := p.brought(ctx, q.Kind, q.Like, q.ID)
		if err != nil {
			return k, err
		}
		if len(k.Doc) == 0 {
			k.Doc = was.Doc
		}
		files = was.Files
	}
	if len(k.Doc) == 0 {
		return k, errLike
	}
	if k.Kind == "face" { // it takes none that it does not name
		for _, n := range face.Named(k.Doc) {
			if b := files[n]; b != nil {
				if k.Files == nil {
					k.Files = map[string][]byte{}
				}
				k.Files[n] = b
			}
		}
	}
	return k, nil
}

// change takes what another app made into the library, and brings it to this device and to all others that have it.
func (p *Panel) change(ctx context.Context, f Found, k face.Pack, q drawn) (id string, err error) {
	l := &p.library
	p.adopt(ctx, f, k.ID, "") // what the device has now is kept first
	if o, ok := l.get(k.ID); len(q.Doc) == 0 && q.Like != "" && !settings.OwnFace(q.Like) && (!ok || o.Pristine) {
		it, err := k.Item()
		if err != nil {
			return "", err
		}
		if !ok || o.Versions[0].V != it.Version {
			if _, err = l.take(k, q.Like, "From the gallery", true, true); err != nil {
				return "", err
			}
		}
		return k.ID, p.hang(ctx, f, k.ID)
	}
	if id, err = p.put(ctx, k, "Changed by your assistant"); err != nil {
		return "", err
	}
	if err = p.hang(ctx, f, id); err != nil {
		return id, err
	}
	if id != k.ID { // it was in use as the gallery has it: the copy takes its place
		if err = p.moved(ctx, f, k.ID, id); err != nil {
			return id, err
		}
	}
	p.spread(ctx, id)
	return id, nil
}

// looking is what another app asks for; the page has no need of it.
func (p *Panel) looking(mux *http.ServeMux) {
	no := func(w http.ResponseWriter, err error) {
		var said refused
		if errors.As(err, &said) { // in its own words
			err = errors.New(string(said))
		}
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	}
	mux.HandleFunc("GET /api/guide/{kind}", func(w http.ResponseWriter, r *http.Request) {
		b, err := references.All.ReadFile(r.PathValue("kind") + ".md")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write(b)
	})
	on := func(path string, do func(w http.ResponseWriter, r *http.Request, f Found)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			f, ok := p.device(r.PathValue("id"))
			if !ok {
				http.NotFound(w, r)
				return
			}
			do(w, r, f)
		})
	}
	take := func(w http.ResponseWriter, r *http.Request) (q drawn, ok bool) {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q) != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return q, false
		}
		return q, true
	}
	on("GET /api/looks/{id}", func(w http.ResponseWriter, r *http.Request, f Found) {
		b, err := p.ask(r.Context(), f, http.MethodGet, "/api/own", nil)
		all := map[string]face.Item{}
		if err == nil {
			err = json.Unmarshal(b, &all)
		}
		if err != nil {
			no(w, err)
			return
		}
		answer(w, map[string]any{"looks": all})
	})
	on("GET /api/looks/{id}/{look}", func(w http.ResponseWriter, r *http.Request, f Found) {
		k, err := p.held(r.Context(), f, r.PathValue("look"))
		if err != nil {
			no(w, err)
			return
		}
		answer(w, map[string]any{"kind": k.Kind, "id": k.ID, "doc": k.Doc, "files": slices.Sorted(maps.Keys(k.Files))})
	})
	on("POST /api/looks/{id}", func(w http.ResponseWriter, r *http.Request, f Found) {
		q, ok := take(w, r)
		if !ok {
			return
		}
		if q.Gone {
			if _, err := p.ask(r.Context(), f, http.MethodPost, "/api/own", face.Pack{ID: q.ID}); err != nil {
				no(w, err)
				return
			}
			p.library.mu.Lock()
			delete(p.library.on[f.ID], q.ID) // the library keeps it
			p.library.mu.Unlock()
			answer(w, map[string]string{"id": q.ID})
			return
		}
		k, err := p.packed(r.Context(), f, q)
		if err != nil {
			no(w, err)
			return
		}
		out := map[string]any{"id": k.ID, "kind": k.Kind}
		colors := true
		if k.Kind == "theme" {
			t, err := face.ReadTheme(k.Doc)
			if err != nil {
				no(w, err)
				return
			}
			// One without colors is only settings: there is nothing of it to bring.
			colors = len(t.Colors) > 0
			out["name"], out["settings"], out["colors"] = t.Name, t.Settings, colors
		} else {
			var is struct {
				Name string
				Use  []string
			}
			_ = json.Unmarshal(k.Doc, &is)
			out["name"], out["use"] = is.Name, is.Use
		}
		if colors {
			id, err := p.change(r.Context(), f, k, q)
			if err != nil {
				no(w, err)
				return
			}
			if out["id"] = id; id != k.ID {
				o, _ := p.library.get(id)
				out["copied"], out["name"] = true, o.Name
			}
		}
		answer(w, out)
	})
	on("POST /api/looks/{id}/picture", func(w http.ResponseWriter, r *http.Request, f Found) {
		q, ok := take(w, r)
		if !ok {
			return
		}
		k, err := p.packed(r.Context(), f, q)
		var b []byte
		if err == nil {
			b, err = p.ask(r.Context(), f, http.MethodPost, "/api/own/picture", web.Picture{Pack: k, Show: q.Show, At: q.At, W: q.W, H: q.H})
		}
		if err != nil {
			no(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	})
}
