package face

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/bruhautomation/igor/internal/settings"
)

// Most is how many faces and themes a device keeps.
const Most = 24

// Pack is a face or a theme on its way, and as it is kept.
type Pack struct {
	Kind  string            `json:"kind"` // face or theme
	ID    string            `json:"id"`
	Doc   json.RawMessage   `json:"doc,omitempty"` // nothing takes it away
	Files map[string][]byte `json:"files,omitempty"`
}

// Item is one that is here.
type Item struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Use     []string `json:"use,omitempty"`
	Version string   `json:"version"` // another one whenever it was changed
}

// Shelf keeps them. A nil one is empty.
type Shelf struct {
	dir  string
	mu   sync.Mutex
	is   map[string]Item
	open map[string]any // the ones in use, read: *Face or *Theme
	bad  map[string]bool
}

// Open reads what is in dir; "" keeps them nowhere but here.
func Open(dir string) *Shelf {
	l := &Shelf{dir: dir, is: map[string]Item{}, open: map[string]any{}, bad: map[string]bool{}}
	if dir == "" {
		return l
	}
	all, _ := filepath.Glob(filepath.Join(dir, "own-*.json"))
	for _, at := range all {
		var p Pack
		b, err := os.ReadFile(at)
		if err == nil {
			err = json.Unmarshal(b, &p)
		}
		if err == nil && p.ID+".json" != filepath.Base(at) {
			err = errors.New("it is not what it is called")
		}
		var it Item
		if err == nil {
			it, _, err = p.read()
		}
		if err != nil {
			slog.Warn("A face or theme of the owner's own is left out", "file", filepath.Base(at), "err", err)
			continue
		}
		l.is[p.ID] = it
	}
	return l
}

// read checks a pack, and answers what is in it.
func (p Pack) read() (it Item, is any, err error) {
	if !settings.OwnFace(p.ID) {
		return it, nil, errors.New("its id has to be own- and then small letters, numbers and dashes")
	}
	it.Kind = p.Kind
	switch p.Kind {
	case "face":
		f, err := ReadFace(p.Doc, p.Files)
		if err != nil {
			return it, nil, err
		}
		it.Name, it.Use, is = f.Name, f.Use, f
	case "theme":
		if len(p.Files) > 0 {
			return it, nil, errors.New("a theme has no files")
		}
		t, err := ReadTheme(p.Doc)
		if err != nil {
			return it, nil, err
		}
		if len(t.Colors) == 0 {
			return it, nil, errors.New("there are no colors in it to keep: it is only settings")
		}
		it.Name, is = t.Name, t
	default:
		return it, nil, errors.New("its kind has to be face or theme")
	}
	h := sha256.New()
	h.Write(plainly(p.Doc))
	for _, n := range slices.Sorted(maps.Keys(p.Files)) {
		fmt.Fprintf(h, "\n%s %d\n", n, len(p.Files[n]))
		h.Write(p.Files[n])
	}
	it.Version = hex.EncodeToString(h.Sum(nil)[:6])
	return it, is, nil
}

// plainly is a document without what it does not matter how somebody wrote it: the order, the spaces.
func plainly(doc []byte) []byte {
	d := json.NewDecoder(bytes.NewReader(doc))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return doc
	}
	b, err := json.Marshal(v)
	if err != nil {
		return doc
	}
	return b
}

// Item checks a pack, and says what it is.
func (p Pack) Item() (Item, error) {
	it, _, err := p.read()
	return it, err
}

func (l *Shelf) at(id string) string { return filepath.Join(l.dir, id+".json") }

// Put takes one in, in place of an older one with the same id.
func (l *Shelf) Put(p Pack) error {
	it, is, err := p.read()
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	was, had := l.is[p.ID]
	if had && was.Kind != it.Kind {
		return fmt.Errorf("there is a %s with that id already", was.Kind)
	}
	if !had && len(l.is) >= Most {
		return fmt.Errorf("there are %d faces and themes already. Remove one first", Most)
	}
	if l.dir != "" {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(l.dir, 0o755); err != nil {
			return err
		}
		if err := settings.Write(l.at(p.ID), b); err != nil {
			return err
		}
	}
	l.is[p.ID] = it
	delete(l.bad, p.ID)
	l.keep(p.ID, is)
	return nil
}

// keep has l.mu. Pictures are large, so only a few stay read.
func (l *Shelf) keep(id string, is any) {
	if _, was := l.open[id]; !was && len(l.open) >= 3 && l.dir != "" {
		clear(l.open)
	}
	l.open[id] = is
}

// Drop takes one away.
func (l *Shelf) Drop(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, is := l.is[id]; !is {
		return nil
	}
	if l.dir != "" {
		if err := os.Remove(l.at(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	delete(l.is, id)
	delete(l.open, id)
	return nil
}

// All are the ones that are here.
func (l *Shelf) All() map[string]Item {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return maps.Clone(l.is)
}

// Pack is one as it came.
func (l *Shelf) Pack(id string) (p Pack, ok bool) {
	if _, is := l.All()[id]; !is || l.dir == "" {
		return p, false
	}
	b, err := os.ReadFile(l.at(id))
	return p, err == nil && json.Unmarshal(b, &p) == nil
}

func (l *Shelf) get(id string) (is any, version string) {
	if l == nil || !settings.OwnFace(id) {
		return nil, ""
	}
	l.mu.Lock()
	it, here := l.is[id]
	is, bad := l.open[id], l.bad[id]
	l.mu.Unlock()
	if !here || bad || is != nil {
		if bad {
			is = nil
		}
		return is, it.Version
	}
	p, ok := l.Pack(id)
	if ok {
		if _, is, _ = p.read(); is != nil {
			l.mu.Lock()
			l.keep(id, is)
			l.mu.Unlock()
		}
	}
	if is == nil {
		l.Spoil(id)
	}
	return is, it.Version
}

// Face is a face, or nil. The version is another one whenever it was changed.
func (l *Shelf) Face(id string) (*Face, string) {
	is, v := l.get(id)
	f, _ := is.(*Face)
	return f, v
}

// Theme is a theme, or nil.
func (l *Shelf) Theme(id string) (*Theme, string) {
	is, v := l.get(id)
	t, _ := is.(*Theme)
	return t, v
}

// Spoil is called when one could not be drawn. It is not tried again until it is changed, or Igor starts anew.
func (l *Shelf) Spoil(id string) {
	if l != nil {
		l.mu.Lock()
		l.bad[id] = true
		l.mu.Unlock()
	}
}

// Spoiled says whether that happened.
func (l *Shelf) Spoiled(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.bad[id]
}

// Offers are the choices there are for a setting: home, screensaver or theme.
func (l *Shelf) Offers(use string) (out []settings.Option) {
	for id, it := range l.All() {
		if it.Kind == use || slices.Contains(it.Use, use) {
			out = append(out, settings.Option{Value: id, Name: it.Name})
		}
	}
	slices.SortFunc(out, func(a, b settings.Option) int {
		return strings.Compare(strings.ToLower(a.Name)+a.Value, strings.ToLower(b.Name)+b.Value)
	})
	return out
}
