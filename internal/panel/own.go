package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
)

// Faces and themes of the owner's own live on the devices they were brought to. A preview here needs them too, so
// they are fetched from whichever device has them, and looked after again a minute later.
type faces struct {
	mu    sync.Mutex
	shelf *face.Shelf
	asked map[string]time.Time
}

// faced is the shelf with everything on it that these settings name.
func (p *Panel) faced(ctx context.Context, set map[string]any) *face.Shelf {
	v := &p.faces
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.shelf == nil {
		v.shelf, v.asked = face.Open(filepath.Join(p.Dir, "faces")), map[string]time.Time{}
	}
	for _, k := range []string{"home.style", "saver.kind", "night.saver", "look.theme"} {
		id, _ := set[k].(string)
		if !settings.OwnFace(id) || time.Since(v.asked[id]) < time.Minute {
			continue
		}
		v.asked[id] = time.Now()
		p.mu.Lock()
		var all []Found
		for _, f := range p.known {
			all = append(all, f)
		}
		p.mu.Unlock()
		for _, f := range all {
			ask, done := context.WithTimeout(ctx, 5*time.Second)
			b, err := p.ask(ask, f, http.MethodGet, "/api/own/"+id, nil)
			done()
			var q face.Pack
			if err != nil || json.Unmarshal(b, &q) != nil || q.ID != id {
				continue
			}
			if len(v.shelf.All()) >= face.Most { // others were looked at before; they can be fetched again
				for old := range v.shelf.All() {
					if old != id {
						_ = v.shelf.Drop(old)
						delete(v.asked, old)
					}
				}
			}
			if v.shelf.Put(q) == nil {
				break
			}
		}
	}
	return v.shelf
}
