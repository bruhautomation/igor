package panel

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
)

// A preview can show what is in the library, what is in the gallery, which has own-gallery- before its id, and one that
// somebody is changing just now, which is own-try.
const (
	inGallery = "own-gallery-"
	tried     = "own-try"
)

// faced finds the faces and themes that these settings name. The first answer is another one whenever one of them was
// changed, and the second reads them.
func (p *Panel) faced(ctx context.Context, set map[string]any, try *face.Pack) (string, func() *face.Shelf) {
	l := &p.library
	need := map[string]string{} // and its version
	for _, k := range lookKeys {
		id, _ := set[k].(string)
		if !settings.OwnFace(id) {
			continue
		}
		kind := "face"
		if k == "look.theme" {
			kind = "theme"
		}
		if need[id] = kind; id == tried || strings.HasPrefix(id, inGallery) {
			continue
		}
		o, ok := l.get(id)
		if !ok { // it may have come to a device some other way
			l.mu.Lock()
			wait := time.Since(l.asked[id]) < time.Minute
			l.asked[id] = time.Now()
			l.mu.Unlock()
			for _, f := range p.every() {
				if wait {
					break
				}
				ask, done := context.WithTimeout(ctx, 5*time.Second)
				wait = p.adopt(ask, f, id, "") != ""
				done()
			}
			o, ok = l.get(id)
		}
		if need[id] = ""; ok {
			need[id] = o.Versions[0].V
		}
	}
	if len(need) == 0 {
		return "", func() *face.Shelf { return nil }
	}
	of, _ := json.Marshal([]any{need, try})
	return string(of), func() *face.Shelf {
		s := face.Open("")
		for _, id := range slices.Sorted(maps.Keys(need)) {
			var k face.Pack
			var err error
			if from, is := strings.CutPrefix(id, inGallery); is {
				k, err = p.brought(ctx, need[id], from, id)
			} else if id == tried && try != nil {
				k, k.ID = *try, tried
			} else {
				k, err = l.pack(id, "")
			}
			if err == nil {
				_ = s.Put(k)
			}
		}
		return s
	}
}
