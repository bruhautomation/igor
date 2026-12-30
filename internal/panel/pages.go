package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/bruhautomation/openigor/internal/pages"
)

// PagesPort is where the devices get their panels.
const PagesPort = 8098

// paged lets a device in to its panel; one that has none is told of none.
func (p *Panel) paged(node string) (port int, key string) {
	if p.Pages != nil && slices.ContainsFunc(p.Pages.Panels(), func(q pages.Panel) bool { return slices.Contains(q.Used, node) }) {
		return PagesPort, p.Pages.Key(node)
	}
	return 0, ""
}

// sorry says what is wrong with a panel, and where when that is known.
func sorry(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	out := map[string]any{"why": err.Error(), "error": err.Error()}
	if at := (*pages.Problem)(nil); errors.As(err, &at) {
		out["page"], out["part"], out["gone"] = at.Page, at.Part, at.Gone
	}
	_ = json.NewEncoder(w).Encode(out)
}

// paging is what the panel editor asks for.
func (p *Panel) paging(mux *http.ServeMux) {
	type asked struct {
		pages.Panel
		Node, Text, Room string
		Page, W, H       int
	}
	on := func(path string, do func(q asked) (any, error)) {
		mux.HandleFunc("POST /api/panels/"+path, func(w http.ResponseWriter, r *http.Request) {
			var q asked
			if p.Pages == nil {
				http.NotFound(w, r)
				return
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&q); err != nil {
				http.Error(w, "That could not be read.", http.StatusBadRequest)
				return
			}
			// Another app names a panel, or writes one as text; the page sends the layout itself.
			var err error
			if len(q.Doc) == 0 && q.Text != "" && path != "read" {
				q.Doc, err = p.Pages.Read(q.Text)
			} else if len(q.Doc) == 0 && q.ID != "" {
				if i := slices.IndexFunc(p.Pages.Panels(), func(o pages.Panel) bool { return o.ID == q.ID }); i >= 0 {
					q.Doc = p.Pages.Panels()[i].Doc
					if q.Name == "" {
						q.Name = p.Pages.Panels()[i].Name
					}
				}
			}
			if err != nil {
				sorry(w, err)
				return
			}
			out, err := do(q)
			if err != nil {
				sorry(w, err)
				return
			}
			if b, is := out.([]byte); is {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(b)
				return
			}
			answer(w, out)
		})
	}
	mux.HandleFunc("GET /api/panels", func(w http.ResponseWriter, r *http.Request) {
		if p.Pages == nil {
			http.NotFound(w, r)
			return
		}
		out := map[string]any{"panels": p.Pages.Panels()}
		if r.URL.Query().Get("things") != "0" {
			out["things"] = p.Pages.Things()
		}
		answer(w, out)
	})
	on("save", func(q asked) (any, error) {
		is, err := p.Pages.Save(q.Panel)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"panel": is}
		if at := (*pages.Problem)(nil); errors.As(p.Pages.Check(is.Doc), &at) {
			out["warn"] = at.Why // it is kept, but something in it is not there now
		}
		return out, nil
	})
	on("undo", func(q asked) (any, error) { return p.Pages.Undo(q.ID) })
	on("remove", func(q asked) (any, error) { defer p.again(); return true, p.Pages.Remove(q.ID) })
	on("give", func(q asked) (any, error) { defer p.again(); return true, p.Pages.Give(q.Node, q.ID) })
	on("text", func(q asked) (any, error) { return p.Pages.Text(q.Doc) })
	on("read", func(q asked) (any, error) { return p.Pages.Read(q.Text) })
	on("uses", func(q asked) (any, error) { return p.Pages.Uses(q.Name, q.Doc) })
	on("before", func(q asked) (any, error) { return p.Pages.Before(q.ID) })
	on("starter", func(q asked) (any, error) { return p.Pages.Starter(q.Room) })
	on("picture", func(q asked) (any, error) { return p.Pages.Picture(q.Doc, q.Page, q.W, q.H) })
}

// again has the devices told what is new now, rather than in half a minute.
func (p *Panel) again() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}
