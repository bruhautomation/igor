package panel

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/bruhautomation/openigor/internal/settings"
)

// House settings are how the owner wants every device to be. They begin with what Igor itself would choose, so
// there is something to go by before anybody has set one. They change nothing by themselves: the page marks the
// devices that are set differently, and brings them back when somebody asks for it.

// apart is what no house begins with: it belongs to a place, lets a device hear or see, or says where things
// come from. Whoever wants the same everywhere can still set it for the house.
var apart = []string{"voice.mute", "bluetooth.pair", "bluetooth.forget", "camera.on", "sound.level", "look.turn", "look.size", "calendar.of", "weather.of", "photos.from", "cast.at", "music.assistant", "music.delay", "battery.once"}

// usual is what a house begins with.
func usual() map[string]any {
	out := map[string]any{}
	for _, d := range settings.List {
		if !d.Own && !slices.Contains(apart, d.Key) {
			out[d.Key] = d.Default
		}
	}
	return out
}

// standard says whether a setting can be one: nothing that belongs to a single device.
func standard(key string) bool {
	if strings.HasPrefix(key, "button.") || slices.Contains([]string{agent, agent2, pause}, key) {
		return len(key) < 80
	}
	i := slices.IndexFunc(settings.List, func(d settings.Def) bool { return d.Key == key })
	return i >= 0 && !settings.List[i].Own
}

// house keeps some of them; for one that is null, each device is as it is. Those in reset go back to how a house
// begins. It answers all there are.
func (p *Panel) house(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var q struct {
			Set   map[string]any
			Reset []string
		}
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
		loose := func(k string, is bool) {
			p.kept.Loose = slices.DeleteFunc(p.kept.Loose, func(x string) bool { return x == k })
			if _, begins := usual()[k]; is && begins {
				p.kept.Loose = append(p.kept.Loose, k)
			}
		}
		for k, v := range q.Set {
			if v == nil {
				delete(p.kept.House, k)
			} else {
				p.kept.House[k] = v
			}
			loose(k, v == nil)
		}
		for _, k := range q.Reset {
			delete(p.kept.House, k)
			loose(k, false)
		}
		p.keep()
		p.mu.Unlock()
	}
	answer(w, map[string]any{"house": p.standards()})
}

func (p *Panel) standards() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := usual()
	maps.DeleteFunc(out, func(k string, _ any) bool { return slices.Contains(p.kept.Loose, k) })
	maps.Copy(out, p.kept.House)
	maps.DeleteFunc(out, func(k string, _ any) bool { return settings.Retired(k) })
	return out
}
