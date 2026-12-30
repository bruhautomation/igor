// Package settings keeps what the owner chose. It writes only when something changed, and then only
// once things have been quiet for a while: a device's old storage may be near the end of its life.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Store is the settings as they are.
type Store struct {
	mu     sync.Mutex
	path   string
	defs   []Def
	at     map[string]int
	is     map[string]any
	watch  []func(key string)
	timer  *time.Timer
	quiet  time.Duration
	saved  string
	Writes int // how often it was written since the start
}

// Open reads the settings kept in dir. has says which hardware is there; settings for other hardware
// are left out.
func Open(dir string, has func(string) bool, buttons ...string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "settings.json"), at: map[string]int{}, is: map[string]any{}, quiet: 4 * time.Second}
	list := List
	if i := slices.IndexFunc(list, func(d Def) bool { return d.Group == "buttons" }); len(buttons) > 0 {
		list = slices.Insert(slices.Clone(list), i, Buttons(buttons, has)...)
	}
	for _, d := range list {
		if d.Acts {
			d.Options = actionsFor(has)
		}
		if d.Needs != "" && has != nil && !has(d.Needs) {
			continue
		}
		s.at[d.Key] = len(s.defs)
		s.defs = append(s.defs, d)
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	var kept map[string]any
	if err := json.Unmarshal(b, &kept); err != nil {
		// A broken file is put aside, not lost, and the device starts anyway.
		_ = os.Rename(s.path, s.path+".broken")
		return s, fmt.Errorf("the settings could not be read, so they start afresh: %w", err)
	}
	for k, v := range kept {
		if d := s.def(k); d == nil {
			s.is[k] = v // of a newer version, or of hardware that is away: keep it
		} else if v, err := d.clean(v); err == nil {
			s.is[k] = v
		}
	}
	s.saved = s.text()
	return s, nil
}

func (s *Store) def(key string) *Def {
	if i, ok := s.at[key]; ok {
		return &s.defs[i]
	}
	return nil
}

// Defs are the settings this device has.
func (s *Store) Defs() []Def {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.defs)
}

// Offer gives a choice its options, for those only known once the device runs.
func (s *Store) Offer(key string, options []Option) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		d.Options = options
	}
}

// clean makes a value one the setting can hold, or says why it cannot.
func (d *Def) clean(v any) (any, error) {
	switch d.Kind {
	case Switch:
		switch v := v.(type) {
		case bool:
			return v, nil
		case string:
			return v == "true" || v == "on", nil
		}
	case Range, Time:
		n, ok := v.(float64)
		if i, is := v.(int); is {
			n, ok = float64(i), true
		}
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			break
		}
		if d.Kind == Time {
			return math.Mod(math.Mod(math.Round(n), 1440)+1440, 1440), nil
		}
		if d.Step > 0 {
			n = d.Min + math.Round((n-d.Min)/d.Step)*d.Step
		}
		return min(max(n, d.Min), d.Max), nil
	case Choice:
		if v, ok := v.(string); ok {
			if len(d.Options) == 0 {
				return v, nil
			}
			for _, o := range d.Options {
				if o.Value == v {
					return v, nil
				}
			}
			return nil, fmt.Errorf("%s has no choice %q", d.Name, v)
		}
	case Many:
		if v, ok := v.(string); ok {
			var out []string
			for _, o := range d.Options {
				if slices.Contains(strings.Split(v, ","), o.Value) {
					out = append(out, o.Value)
				}
			}
			return strings.Join(out, ","), nil
		}
	case Text:
		if v, ok := v.(string); ok {
			if r := []rune(strings.TrimSpace(v)); len(r) <= 200 {
				return string(r), nil
			}
			return nil, fmt.Errorf("%s is too long", d.Name)
		}
	}
	return nil, fmt.Errorf("%s cannot be %v", d.Name, v)
}

// Get is a setting's value, or its default.
func (s *Store) Get(key string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.is[key]; ok {
		return v
	}
	if d := s.def(key); d != nil {
		return d.Default
	}
	return nil
}

// Is is a switch; Num a number; Str a text or a choice.
func (s *Store) Is(key string) bool     { v, _ := s.Get(key).(bool); return v }
func (s *Store) Num(key string) float64 { v, _ := s.Get(key).(float64); return v }
func (s *Store) Str(key string) string  { v, _ := s.Get(key).(string); return v }

// Set changes a setting, tells whoever watches, and has it kept.
func (s *Store) Set(key string, v any) error {
	s.mu.Lock()
	d := s.def(key)
	if d == nil {
		s.mu.Unlock()
		return fmt.Errorf("there is no setting %q", key)
	}
	v, err := d.clean(v)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	was, ok := s.is[key]
	if !ok {
		was = d.Default
	}
	if was == v {
		s.mu.Unlock()
		return nil
	}
	s.is[key] = v
	if s.timer == nil {
		s.timer = time.AfterFunc(s.quiet, func() { _ = s.Save() })
	} else {
		s.timer.Reset(s.quiet)
	}
	watch := slices.Clone(s.watch)
	s.mu.Unlock()
	for _, f := range watch {
		f(key)
	}
	return nil
}

// Watch calls f whenever a setting changed.
func (s *Store) Watch(f func(key string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watch = append(s.watch, f)
}

// Shown says whether a setting makes sense as the others are.
func (s *Store) Shown(d Def) bool {
	if d.When == "" {
		return true
	}
	key, want, _ := strings.Cut(d.When, "=")
	if up := s.def(key); up != nil && !s.Shown(*up) {
		return false
	}
	return slices.Contains(strings.Split(want, "|"), fmt.Sprint(s.Get(key)))
}

func (s *Store) text() string {
	b, _ := json.MarshalIndent(s.is, "", " ")
	return string(b)
}

// Save writes the settings, when they are not what was written last.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.text()
	if now == s.saved {
		return nil
	}
	if err := Write(s.path, []byte(now)); err != nil {
		slog.Error("The settings could not be kept", "err", err)
		return err
	}
	s.saved = now
	s.Writes++
	return nil
}

// Write replaces a file whole: after a power cut there is the old one or the new one.
func Write(path string, b []byte) error {
	f, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Dir is where the settings are kept.
func (s *Store) Dir() string { return filepath.Dir(s.path) }
