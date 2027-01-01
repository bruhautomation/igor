package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/bruhautomation/igor/gallery"
	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
	"github.com/bruhautomation/igor/skills/customize-igor/references"
)

// Faces, themes and sets of sounds for another app that manages the house: what the gallery has, what a device has,
// and a way to change it. The devices judge what is in them; this finds the files and passes things on.

// shelves are the kinds of things in the gallery: their folder, and the file that says what one is.
var shelves = map[string][2]string{"face": {"faces", "face.json"}, "theme": {"themes", "theme.json"}, "sounds": {"sounds", "sounds.json"}, "panel": {"panels", "panel.yaml"}}

// shown is one thing of the gallery.
type shown struct {
	Kind  string   `json:"kind"`
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	About string   `json:"about"`
	Use   []string `json:"use,omitempty"`
}

func displayed() []shown {
	out := []shown{}
	for kind, at := range shelves {
		all, _ := fs.ReadDir(gallery.All, at[0])
		for _, d := range all {
			one := shown{Kind: kind, ID: d.Name()}
			b, err := gallery.All.ReadFile(path.Join(at[0], d.Name(), "about.json"))
			if !d.IsDir() || err != nil || json.Unmarshal(b, &one) != nil {
				continue
			}
			if b, _ := gallery.All.ReadFile(path.Join(at[0], d.Name(), at[1])); kind == "face" {
				var f struct{ Use []string }
				_ = json.Unmarshal(b, &f)
				one.Use = f.Use
			}
			out = append(out, one)
		}
	}
	slices.SortFunc(out, func(a, b shown) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID)) })
	return out
}

// taken is what a thing of the gallery is, or nil.
func taken(kind, id string) []byte {
	at, is := shelves[kind]
	if !is || !fs.ValidPath(id) || strings.Contains(id, "/") {
		return nil
	}
	b, _ := gallery.All.ReadFile(path.Join(at[0], id, at[1]))
	return b
}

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
	files := map[string][]byte{}
	if b := taken(q.Kind, q.Like); b != nil && q.Like != "" && (q.Kind == "face" || q.Kind == "theme") {
		if len(k.Doc) == 0 {
			k.Doc = b
		}
		for _, n := range face.Named(b) {
			files[n], _ = gallery.All.ReadFile(path.Join(shelves[q.Kind][0], q.Like, n))
		}
	} else if q.Like != "" {
		was, err := p.held(ctx, f, q.Like)
		if err != nil {
			return k, err
		}
		if k.Kind = was.Kind; len(k.Doc) == 0 {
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
	mux.HandleFunc("GET /api/gallery", func(w http.ResponseWriter, _ *http.Request) { answer(w, map[string]any{"gallery": displayed()}) })
	mux.HandleFunc("GET /api/gallery/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		b := taken(kind, r.PathValue("id"))
		if b == nil {
			http.NotFound(w, r)
		} else if kind == "panel" {
			answer(w, map[string]string{"text": string(b)})
		} else {
			answer(w, map[string]any{"doc": json.RawMessage(b)})
		}
	})
	// A set of sounds of the gallery comes to every device, and the answer is which setting is for which of them.
	mux.HandleFunc("POST /api/gallery/sounds/{id}", func(w http.ResponseWriter, r *http.Request) {
		var s face.Sounds
		b := taken("sounds", r.PathValue("id"))
		if b == nil || json.Unmarshal(b, &s) != nil {
			http.NotFound(w, r)
			return
		}
		set := map[string]string{}
		for _, when := range slices.Sorted(maps.Keys(s.Sounds)) {
			b, err := gallery.All.ReadFile(path.Join("sounds", r.PathValue("id"), s.Sounds[when]))
			if err == nil {
				set["sound."+when], err = p.sung(s.Name+": "+strings.TrimSuffix(s.Sounds[when], ".wav"), b)
			}
			if err != nil {
				no(w, err)
				return
			}
		}
		p.tuned(r.Context())
		answer(w, map[string]any{"name": s.Name, "set": set})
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
			if _, err := p.ask(r.Context(), f, http.MethodPost, "/api/own", k); err != nil {
				no(w, err)
				return
			}
			p.faces.mu.Lock()
			delete(p.faces.asked, k.ID) // the preview looks anew
			p.faces.mu.Unlock()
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
