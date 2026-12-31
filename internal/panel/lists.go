package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/web"
)

// What Home Assistant knows is chosen here, and never typed: the assistants that answer, the weather,
// the folders with photos. The assistants are settings of Home Assistant's, one for each wake word of a
// device; the panel shows them among the device's own.

// Pick is a choice Home Assistant keeps for a device.
type Pick struct {
	Entity  string
	Value   string
	Options []string
}

// Lists are what settings can be chosen from, by their key.
type Lists map[string][]settings.Option

const (
	agent  = "house.agent"  // who answers after the first wake word
	agent2 = "house.agent2" // and after the second
	pause  = "house.pause"  // when it takes somebody to be done speaking
	word   = "house.word"   // Home Assistant's record of the wake words, which it finds the assistant by
	word2  = "house.word2"
)

// picks finds the kind of such a choice by the end of its unique id.
func pickOf(unique string) string {
	for end, key := range map[string]string{"-pipeline": agent, "-pipeline_2": agent2, "-vad_sensitivity": pause, "-wake_word": word, "-wake_word_2": word2} {
		if strings.HasSuffix(unique, end) {
			return key
		}
	}
	return ""
}

var pickNames = map[string]map[string]string{
	pause: {"default": "Normal", "relaxed": "Waits longer", "aggressive": "Answers sooner"},
	agent: {"preferred": "Home Assistant's preferred one"}, agent2: {"preferred": "Home Assistant's preferred one"},
}

// dress adds what Home Assistant keeps for a device to its settings, and lists to choose from.
func dress(is *web.State, f Found, lists Lists) {
	if is == nil {
		return
	}
	pick := func(key, name, tip, when string) (web.Setting, bool) {
		p, ok := f.Picks[key]
		if !ok || len(p.Options) == 0 {
			return web.Setting{}, false
		}
		s := web.Setting{Key: key, Name: name, Tip: tip, Kind: settings.Choice, Value: p.Value, When: when}
		for _, o := range p.Options {
			s.Options = append(s.Options, settings.Option{Value: o, Name: cmp.Or(pickNames[key][o], o)})
		}
		return s, true
	}
	for i := range is.Groups {
		g := &is.Groups[i]
		var out []web.Setting
		add := func(s web.Setting, ok bool) {
			if ok {
				out = append(out, s)
			}
		}
		for _, s := range g.Settings {
			if l := lists[s.Key]; len(l) > 0 && s.Kind == settings.Text {
				s.Kind, s.Options = settings.Choice, l
				if v, _ := s.Value.(string); !slices.ContainsFunc(l, func(o settings.Option) bool { return o.Value == v }) {
					s.Options = append(slices.Clone(l), settings.Option{Value: v, Name: cmp.Or(v, "None") + map[bool]string{true: " (not there now)"}[v != ""]})
				}
			}
			if l := lists[s.Key]; s.Kind == settings.Many && len(l) > 0 && s.Key == "calendar.of" {
				s.Options = slices.Clone(l)
				is, _ := s.Value.(string)
				for _, v := range strings.Split(is, ",") {
					if v != "" && !slices.ContainsFunc(l, func(o settings.Option) bool { return o.Value == v }) {
						s.Options = append(s.Options, settings.Option{Value: v, Name: v + " (not there now)"})
					}
				}
			}
			out = append(out, s)
			switch s.Key {
			case "voice.word":
				add(pick(agent, "Voice agent", "Which of Home Assistant's assistants answers after this wake word, a button or a touch. Make more of them in Home Assistant under Settings, Voice assistants.", ""))
			case "voice.word2":
				var some []string
				for _, o := range s.Options {
					if o.Value != "" {
						some = append(some, o.Value)
					}
				}
				add(pick(agent2, "Second voice agent", "Which assistant answers after the second wake word, so that each can have a voice and a character of its own.", "voice.word2="+strings.Join(some, "|")))
			case "voice.follow":
				add(pick(pause, "When you stop talking", "How long a silence it takes before it answers. Waits longer is for those who think while they talk.", ""))
			}
		}
		g.Settings = out
	}
}

// split takes what Home Assistant keeps out of what is to be set, and sets it there. It answers what
// went wrong, by setting.
func (p *Panel) split(ctx context.Context, f Found, set map[string]any) (own map[string]any, bad map[string]string) {
	own, bad = map[string]any{}, map[string]string{}
	for k, v := range set {
		if !strings.HasPrefix(k, "house.") {
			own[k] = v
			continue
		}
		pick, ok := f.Picks[k]
		to, _ := v.(string)
		err := errors.New("Home Assistant has no such choice for it")
		if ok && slices.Contains(pick.Options, to) && p.Choose != nil {
			err = p.Choose(ctx, pick.Entity, to)
		}
		if err != nil {
			bad[k] = err.Error()
		}
	}
	return own, bad
}

// agree gives Home Assistant's record of a device's wake words what the device has. It finds the assistant
// for a wake word by its record, and does not hear of a change that was made on the device or here.
func (p *Panel) agree(ctx context.Context, f Found, is *web.State) {
	if p.Choose == nil {
		return
	}
	for _, k := range [][2]string{{"voice.word", word}, {"voice.word2", word2}} {
		pick, ok := f.Picks[k[1]]
		if !ok {
			continue
		}
		for _, g := range is.Groups {
			for _, s := range g.Settings {
				if s.Key != k[0] {
					continue
				}
				want := "no_wake_word"
				for _, o := range s.Options {
					if o.Value != "" && o.Value == s.Value {
						want = o.Name
					}
				}
				if want == pick.Value || !slices.Contains(pick.Options, want) {
					continue
				}
				if err := p.Choose(ctx, pick.Entity, want); err != nil {
					slog.Warn("Home Assistant did not take a wake word", "of", f.Name, "err", err)
				}
			}
		}
	}
}

// Choose sets one of a device's choices in Home Assistant.
func (h House) Choose(ctx context.Context, entity, option string) error {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return err
	}
	defer t.c.Close()
	return t.ask("call_service", map[string]any{"domain": "select", "service": "select_option", "service_data": map[string]any{"option": option}, "target": map[string]any{"entity_id": entity}}, false, nil)
}

// Lists asks for the weather there is, and the folders of the media.
func (h House) Lists(ctx context.Context) (Lists, error) {
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return nil, err
	}
	defer t.c.Close()
	out := Lists{}
	var states []struct {
		EntityID   string `json:"entity_id"`
		Attributes struct {
			Name string `json:"friendly_name"`
		} `json:"attributes"`
	}
	if err := t.ask("get_states", nil, false, &states); err != nil {
		return nil, err
	}
	var plans []ha.Calendar
	for _, s := range states {
		if strings.HasPrefix(s.EntityID, "calendar.") {
			plans = append(plans, ha.Calendar{ID: s.EntityID, Name: cmp.Or(s.Attributes.Name, s.EntityID)})
		}
		if strings.HasPrefix(s.EntityID, "weather.") {
			out["weather.of"] = append(out["weather.of"], settings.Option{Value: s.EntityID, Name: cmp.Or(s.Attributes.Name, s.EntityID)})
		}
	}
	ha.Tint(ctx, plans, t.asker())
	for _, c := range plans {
		out["calendar.of"] = append(out["calendar.of"], settings.Option{Value: c.ID, Name: c.Name, Color: c.Color})
	}
	for _, k := range []string{"weather.of", "calendar.of"} {
		slices.SortFunc(out[k], func(a, b settings.Option) int { return strings.Compare(a.Name, b.Name) })
	}
	// the folders, and those in them
	const root = "media-source://media_source/local/"
	type folder struct{ id, name string }
	for todo, n := []folder{{root + ".", ""}}, 0; len(todo) > 0 && n < 15; n++ {
		var m struct {
			Children []struct {
				Title  string `json:"title"`
				ID     string `json:"media_content_id"`
				Folder bool   `json:"can_expand"`
			} `json:"children"`
		}
		if t.ask("media_source/browse_media", map[string]any{"media_content_id": todo[0].id}, false, &m) == nil {
			for _, k := range m.Children {
				path, ok := strings.CutPrefix(k.ID, root)
				if !k.Folder || !ok || len(out["photos.from"]) > 60 {
					continue
				}
				if u, err := url.PathUnescape(path); err == nil {
					path = u
				}
				name := strings.TrimPrefix(todo[0].name+" / "+k.Title, " / ")
				out["photos.from"] = append(out["photos.from"], settings.Option{Value: strings.TrimPrefix(path, "./"), Name: name})
				if strings.Count(name, " / ") < 2 {
					todo = append(todo, folder{k.ID, name})
				}
			}
		}
		todo = todo[1:]
	}
	return out, nil
}

// asker is this line for what the devices ask as well.
func (t *talk) asker() ha.Asker {
	return func(_ context.Context, cmd map[string]any) (json.RawMessage, error) {
		what, _ := cmd["type"].(string)
		var r json.RawMessage
		err := t.ask(what, cmd, false, &r)
		return r, err
	}
}

// Agenda is what calendars hold, for a preview.
func (h House) Agenda(ctx context.Context, ids []string) (*ha.Agenda, error) {
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	t, err := h.call(ctx)
	if err != nil {
		return nil, err
	}
	defer t.c.Close()
	var states []struct {
		EntityID string `json:"entity_id"`
	}
	if err := t.ask("get_states", nil, false, &states); err != nil {
		return nil, err
	}
	var all []ha.Calendar
	for _, s := range states {
		if strings.HasPrefix(s.EntityID, "calendar.") {
			all = append(all, ha.Calendar{ID: s.EntityID})
		}
	}
	ha.Tint(ctx, all, t.asker())
	from, to := ha.Span(time.Now())
	return ha.Events(ctx, slices.DeleteFunc(all, func(c ha.Calendar) bool { return !slices.Contains(ids, c.ID) }), from, to, t.asker())
}

// plan is that, kept for some minutes; nil has the preview make something up.
func (p *Panel) plan(set *settings.Store) *ha.Agenda {
	of := set.Str("calendar.of")
	if of == "" || p.Agenda == nil {
		return nil
	}
	p.mu.Lock()
	is, at := p.plans[of], p.plansAt
	p.mu.Unlock()
	if is != nil && time.Since(at) < 5*time.Minute {
		return is
	}
	a, err := p.Agenda(context.Background(), strings.Split(of, ","))
	if err != nil {
		slog.Info("No calendar for the preview", "why", err)
		return nil
	}
	p.mu.Lock()
	if time.Since(p.plansAt) > 5*time.Minute || len(p.plans) > 8 {
		p.plans, p.plansAt = map[string]*ha.Agenda{}, time.Now()
	}
	p.plans[of] = a
	p.mu.Unlock()
	return a
}

// listed are the lists, asked for at most every other minute.
func (p *Panel) listed(ctx context.Context) Lists {
	p.mu.Lock()
	is, at := p.lists, p.listsAt
	p.mu.Unlock()
	if p.Lists == nil || is != nil && time.Since(at) < 2*time.Minute {
		return is
	}
	l, err := p.Lists(ctx)
	if err != nil {
		return is
	}
	p.mu.Lock()
	p.lists, p.listsAt = l, time.Now()
	p.mu.Unlock()
	return l
}
