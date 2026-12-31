package panel

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/bruhautomation/openigor/internal/settings"
)

// House settings are how the owner wants every device to be. They change nothing by themselves: the page
// marks the devices that are set differently, and brings them back when somebody asks for it.

// standard says whether a setting can be one: nothing that belongs to a single device.
func standard(key string) bool {
	if strings.HasPrefix(key, "button.") || slices.Contains([]string{agent, agent2, pause}, key) {
		return len(key) < 80
	}
	i := slices.IndexFunc(settings.List, func(d settings.Def) bool { return d.Key == key })
	return i >= 0 && !settings.List[i].Own
}

// house keeps some of them; one that is null is let go. It answers all there are.
func (p *Panel) house(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var q struct{ Set map[string]any }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
			http.Error(w, "That could not be read.", http.StatusBadRequest)
			return
		}
		for k, v := range q.Set {
			ok := v == nil || standard(k) || settings.Retired(k)
			switch v := v.(type) {
			case nil, bool, float64:
			case string:
				ok = ok && len(v) <= 5000
			default:
				ok = false
			}
			if !ok {
				http.Error(w, "“"+k+"” cannot be a house setting.", http.StatusBadRequest)
				return
			}
		}
		p.mu.Lock()
		if p.kept.House == nil {
			p.kept.House = map[string]any{}
		}
		for k, v := range q.Set {
			if v == nil {
				delete(p.kept.House, k)
			} else {
				p.kept.House[k] = v
			}
		}
		p.keep()
		p.mu.Unlock()
	}
	answer(w, map[string]any{"house": p.standards()})
}

func (p *Panel) standards() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]any{}
	maps.Copy(out, p.kept.House)
	maps.DeleteFunc(out, func(k string, _ any) bool { return settings.Retired(k) })
	return out
}
