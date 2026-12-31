package pages

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the app's image need not have the time zones

	"github.com/bruhautomation/openigor/internal/settings"
)

const (
	keptBefore = 20 // versions of each panel, for Undo
	mostPanels = 60
)

// Thing is something in the house that a panel may hold.
type Thing struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Room  string `json:"room"`
	Floor string `json:"floor"`
}

// Panel is one layout and the devices that show it.
type Panel struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Theme string          `json:"theme"` // in place of the layout's own look; "" leaves that
	Doc   json.RawMessage `json:"doc"`
	Used  []string        `json:"used"`
	Undo  bool            `json:"undo"`
}

// version is a panel as it was, or is.
type version struct {
	Name  string          `json:"name"`
	Theme string          `json:"theme,omitempty"`
	Doc   json.RawMessage `json:"doc"`
}

type kept struct {
	version
	ID     string    `json:"id"`
	Before []version `json:"before,omitempty"`

	doc  any              // it, read
	made map[string]*made // for the screens, by what it was made with
}

// Book is the panels there are, which device shows which, and the devices that are here now.
type Book struct {
	l      *Live
	path   string
	now    func() time.Time
	charts *charts
	hands  hands
	drawn  chan struct{} // pictures being drawn at once

	mu     sync.Mutex
	panels []*kept
	given  map[string]string // device -> panel
	keys   map[string]string // device -> its secret
	icons  map[string]string
	here   map[string]*session
	asking map[string]bool // icons
	tries  tries
}

type onDisk struct {
	Panels []*kept           `json:"panels"`
	Given  map[string]string `json:"given"`
	Keys   map[string]string `json:"keys"`
}

// Open reads the panels kept in dir, and follows the house over l.
func Open(dir string, l *Live) (*Book, error) {
	b := &Book{l: l, path: filepath.Join(dir, "pages.json"), now: time.Now, given: map[string]string{}, keys: map[string]string{},
		icons: map[string]string{}, here: map[string]*session{}, asking: map[string]bool{}, drawn: make(chan struct{}, 2)}
	b.charts = &charts{l: l, now: func() time.Time { return b.now() }, changed: func() { b.changed(nil) }, have: map[string]*chart{}}
	b.hands = hands{l: l, wants: map[string]*wanted{}}
	raw, err := os.ReadFile(b.path)
	if err == nil {
		is := onDisk{Given: b.given, Keys: b.keys}
		if err := json.Unmarshal(raw, &is); err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", b.path, err)
		}
		for _, k := range is.Panels {
			if k == nil {
				continue
			}
			if k.doc, err = fromJSON(k.Doc); err != nil {
				return nil, fmt.Errorf("%s: the panel %s: %w", b.path, k.Name, err)
			}
			b.panels = append(b.panels, k)
		}
		if is.Given != nil {
			b.given = is.Given
		}
		if is.Keys != nil {
			b.keys = is.Keys
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if raw, err := os.ReadFile(b.iconsAt()); err == nil {
		_ = json.Unmarshal(raw, &b.icons)
		if b.icons == nil {
			b.icons = map[string]string{}
		}
	}
	l.mu.Lock()
	l.on = append(l.on, b.changed)
	l.mu.Unlock()
	return b, nil
}

func (b *Book) iconsAt() string { return filepath.Join(filepath.Dir(b.path), "icons.json") }

// save writes it all down. The caller holds b.mu, and puts back what it changed when this fails.
func (b *Book) save() error {
	raw, err := json.Marshal(onDisk{b.panels, b.given, b.keys})
	if err != nil {
		return err
	}
	return settings.Write(b.path, raw)
}

func (b *Book) find(id string) *kept {
	for _, k := range b.panels {
		if k.ID == id {
			return k
		}
	}
	return nil
}

var errNoPanel = errors.New("There is no such panel.")

func (b *Book) panel(k *kept) Panel {
	p := Panel{ID: k.ID, Name: k.Name, Theme: k.Theme, Doc: slices.Clone(k.Doc), Used: []string{}, Undo: len(k.Before) > 0}
	for _, node := range sorted(b.given) {
		if b.given[node] == k.ID {
			p.Used = append(p.Used, node)
		}
	}
	return p
}

func sorted[T any](m map[string]T) []string { return slices.Sorted(maps.Keys(m)) }

// Panels lists them by name.
func (b *Book) Panels() []Panel {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Panel{}
	for _, k := range b.panels {
		out = append(out, b.panel(k))
	}
	slices.SortStableFunc(out, func(x, y Panel) int { return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return out
}

// Save keeps a panel, a new one where it has no ID. What is wrong with its layout is a *Problem; a thing
// that Home Assistant does not have now is not, for it may be back tomorrow.
func (b *Book) Save(p Panel) (Panel, error) {
	doc, err := fromJSON(p.Doc)
	if err != nil {
		return p, err
	}
	name := first(strings.Join(strings.Fields(p.Name), " "), 40)
	if d, ok := doc.(*dict); ok && name == "" {
		name = first(strings.Join(strings.Fields(text(d.is["name"])), " "), 40)
	}
	if name == "" {
		name = "Panel"
	}
	if err := b.good(doc, name, p.Theme, false); err != nil {
		return p, err
	}
	is := version{name, p.Theme, asJSON(doc)}
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.find(p.ID)
	if k == nil {
		if p.ID != "" {
			return p, errNoPanel
		}
		if len(b.panels) >= mostPanels {
			return p, fmt.Errorf("There can be %d panels.", mostPanels)
		}
		id := make([]byte, 6)
		_, _ = rand.Read(id)
		k = &kept{ID: hex.EncodeToString(id), version: is, doc: doc}
		b.panels = append(b.panels, k)
		if err := b.save(); err != nil {
			b.panels = b.panels[:len(b.panels)-1]
			return p, err
		}
		return b.panel(k), nil
	}
	if k.Name == is.Name && k.Theme == is.Theme && string(k.Doc) == string(is.Doc) {
		return b.panel(k), nil
	}
	was := *k
	k.Before = append(slices.Clone(k.Before), k.version)
	k.Before = k.Before[max(0, len(k.Before)-keptBefore):]
	k.version, k.doc, k.made = is, doc, nil
	if err := b.save(); err != nil {
		*k = was
		return p, err
	}
	b.nudge(nil)
	return b.panel(k), nil
}

// Undo makes a panel what it was before its last change.
func (b *Book) Undo(id string) (Panel, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.find(id)
	if k == nil {
		return Panel{}, errNoPanel
	}
	if len(k.Before) == 0 {
		return b.panel(k), errors.New("There is nothing to undo.")
	}
	was := *k
	is := k.Before[len(k.Before)-1]
	doc, err := fromJSON(is.Doc)
	if err != nil {
		return b.panel(k), err
	}
	k.version, k.Before, k.doc, k.made = is, k.Before[:len(k.Before)-1], doc, nil
	if err := b.save(); err != nil {
		*k = was
		return b.panel(k), err
	}
	b.nudge(nil)
	return b.panel(k), nil
}

// Before is the layout Undo would bring back.
func (b *Book) Before(id string) (json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if k := b.find(id); k == nil {
		return nil, errNoPanel
	} else if len(k.Before) == 0 {
		return nil, errors.New("There is nothing to undo.")
	} else {
		return k.Before[len(k.Before)-1].Doc, nil
	}
}

// Remove forgets a panel. The devices that show it show none then.
func (b *Book) Remove(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := b.find(id)
	if k == nil {
		return errNoPanel
	}
	panels, given := b.panels, b.given
	b.panels = slices.DeleteFunc(slices.Clone(panels), func(o *kept) bool { return o == k })
	b.given = maps.Clone(given)
	maps.DeleteFunc(b.given, func(_, p string) bool { return p == id })
	if err := b.save(); err != nil {
		b.panels, b.given = panels, given
		return err
	}
	b.nudge(nil)
	return nil
}

var node = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

// Give has a device show a panel, or with "" none.
func (b *Book) Give(device, panel string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !node.MatchString(device) {
		return errors.New("There is no such device.")
	}
	if panel != "" && b.find(panel) == nil {
		return errNoPanel
	}
	given := b.given
	b.given = maps.Clone(given)
	if b.given[device] = panel; panel == "" {
		delete(b.given, device)
	}
	if err := b.save(); err != nil {
		b.given = given
		return err
	}
	b.nudge(nil)
	return nil
}

// Key is what lets a device in, made when it is first asked for. It is "" where that cannot be kept.
func (b *Book) Key(device string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if k := b.keys[device]; k != "" {
		return k
	}
	if !node.MatchString(device) {
		return ""
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	b.keys[device] = base64.RawURLEncoding.EncodeToString(raw)
	if err := b.save(); err != nil {
		slog.Error("A device's key cannot be kept", "err", err)
		delete(b.keys, device)
	}
	return b.keys[device]
}

// Whose is the device a key belongs to, or "".
func (b *Book) Whose(key string) string { return b.whose(key) }

// changed is the house saying that some things are different, or with nil that anything may be.
func (b *Book) changed(touched map[string]bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nudge(touched)
}

func (b *Book) nudge(touched map[string]bool) {
	for _, s := range b.here {
		s.stir(touched)
	}
}

// unfit are the kinds of thing that say nothing on a panel.
var unfit = []string{"ai_task", "assist_satellite", "automation", "conversation", "device_tracker", "event", "image", "notify", "person", "stt",
	"tag", "tts", "update", "wake_word", "zone"}

// Things is everything a panel may hold.
func (b *Book) Things() []Thing {
	v, out := b.l.view(), []Thing{}
	for id, r := range v.things {
		if v.hidden[id] || slices.Contains(unfit, domain(id)) {
			continue
		}
		t := Thing{ID: id, Name: r.name(id), Kind: domain(id)}
		if a := v.areas[v.at[id]]; a != nil {
			t.Room, t.Floor = a.name, a.floor
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(x, y Thing) int {
		return cmp.Or(cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)), cmp.Compare(x.ID, y.ID))
	})
	return out
}

// ------------------------------------------------------------ made of them

// Check says what is wrong with a layout, as a *Problem where it can say where.
func (b *Book) Check(doc json.RawMessage) error {
	d, err := fromJSON(doc)
	if err != nil {
		return err
	}
	return b.good(d, "", "", true)
}

// Uses is every thing a layout shows or works, at any time of day, in order.
func (b *Book) Uses(name string, doc json.RawMessage) ([]string, error) {
	d, err := fromJSON(doc)
	if err != nil {
		return nil, err
	}
	v, all := b.l.view(), map[string]bool{}
	if !v.learnt {
		return nil, errors.New("Home Assistant has not told us about its rooms yet. Try again in a moment.")
	}
	for _, part := range []string{"morning", "day", "evening", "night"} {
		m, err := build(&v, d, asks{name: name, when: "day", part: part, icons: b.paths(), kept: true})
		if err != nil {
			return nil, err
		}
		for id := range m.uses {
			all[id] = true
		}
		for id := range m.moves {
			all[id] = true
		}
		for _, p := range m.presses {
			for _, id := range p.of {
				all[id] = true
			}
			if p.now != nil && p.now.run != "" {
				all[p.now.run] = true
			}
		}
	}
	return append([]string{}, slices.Sorted(maps.Keys(all))...), nil
}

// good says whether a layout can be used; with all, also whether everything in it is there.
func (b *Book) good(doc any, name, theme string, all bool) error {
	if theme != "" && theme != "auto" && theme != "gray" && theme != "vesper" && !slices.Contains(themes, theme) {
		return errors.New("There is no such look. There are auto, gray, day, evening, night, medium and dark.")
	}
	v := b.l.view()
	with := asks{name: name, theme: theme, when: "day", part: "evening", icons: b.paths()}
	m, err := build(&v, doc, with)
	if err != nil {
		return err
	}
	if len(m.wants) > 0 {
		ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		b.getIcons(ctx, m.wants)
		with.icons = b.paths()
		if m, err = build(&v, doc, with); err != nil {
			return err
		}
	}
	if all && v.up && m.wrong != nil {
		return m.wrong
	}
	return nil
}

func (b *Book) paths() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.icons)
}

// getIcons finds icons that are not at hand, and keeps them.
func (b *Book) getIcons(ctx context.Context, names []string) {
	b.mu.Lock()
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { _, have := b.icons[n]; return have || b.asking[n] })
	for _, n := range names {
		b.asking[n] = true
	}
	b.mu.Unlock()
	if len(names) == 0 {
		return
	}
	found, err := b.l.icons(ctx, names)
	if err != nil {
		slog.Warn("No icons", "why", err)
	}
	done := func() {
		for _, n := range names {
			delete(b.asking, n)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil { // the pages are drawn without them meanwhile
		time.AfterFunc(time.Minute, func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			done()
			b.nudge(nil)
		})
	} else {
		done()
	}
	if len(found) == 0 {
		return
	}
	b.icons = maps.Clone(b.icons)
	maps.Copy(b.icons, found)
	keep := maps.Clone(b.icons)
	maps.DeleteFunc(keep, func(_, path string) bool { return path == "" })
	if raw, err := json.Marshal(keep); err == nil {
		if err := settings.Write(b.iconsAt(), raw); err != nil {
			slog.Warn("The icons cannot be kept", "err", err)
		}
	}
	b.nudge(nil)
}

// partOf is the theme of the hour, and which part of the day it is.
func partOf(t time.Time, dark bool) (theme, part string) {
	switch h := t.Hour(); {
	case h >= 22 || h < 6:
		theme = "night"
	case dark:
		theme = "evening"
	default:
		theme = "day"
	}
	switch h := t.Hour(); {
	case h >= 21 || h < 5:
		part = "night"
	case h < 11:
		part = "morning"
	case h >= 17 || dark:
		part = "evening"
	default:
		part = "day"
	}
	return theme, part
}

// made is a panel as a screen that shows it has it now.
func (b *Book) made(k *kept, old bool) (*made, error) {
	_, turn, loc, _, dark := b.l.glance()
	theme, part := partOf(b.now().In(loc), dark)
	b.mu.Lock()
	key := fmt.Sprint(turn, theme, part, len(b.icons), old)
	doc, name, look, icons, have := k.doc, k.Name, k.Theme, b.icons, k.made[key]
	b.mu.Unlock()
	if have != nil {
		return have, nil
	}
	v := b.l.view()
	m, err := build(&v, doc, asks{name: name, theme: look, when: theme, part: part, icons: icons, kept: true, old: old})
	if err != nil {
		return nil, err
	}
	if m.wrong != nil {
		slog.Info("Something on a panel is not there", "panel", name, "what", m.wrong)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if v.turn == turn && k.doc == doc {
		if len(k.made) > 3 {
			k.made = nil
		}
		if k.made == nil {
			k.made = map[string]*made{}
		}
		k.made[key] = m
	}
	return m, nil
}
