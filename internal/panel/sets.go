package panel

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/waves"
	"github.com/bruhautomation/igor/internal/web"
)

// A set of sounds of the owner's own says which sound is for which moment. A device does not know sets, only its
// settings of sounds. So the library remembers which device uses which set, for as long as its settings say the same.

// tuneset is the document of one.
type tuneset struct {
	Igor   int               `json:"igor"`
	Name   string            `json:"name"`
	Theme  string            `json:"theme,omitempty"` // what is not named below is this theme's; without one it stays as it was
	Sounds map[string]string `json:"sounds"`          // for each moment a choice of its setting
}

// worn is which set a device uses, and which version of it.
type worn struct {
	ID string `json:"id"`
	V  string `json:"v"`
}

func soundDef(key string) *settings.Def {
	i := slices.IndexFunc(settings.List, func(d settings.Def) bool { return d.Key == key && d.Sound != "" })
	if i < 0 {
		return nil
	}
	return &settings.List[i]
}

func readSet(doc []byte) (s tuneset, err error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("it could not be read: %w", err)
	}
	if d.More() {
		return s, errors.New("there is something after its end")
	}
	if s.Name = called(s.Name); s.Igor != 1 || s.Name == "" || len([]rune(s.Name)) > 40 {
		return s, errors.New(`a set of sounds begins with "igor": 1 and has a "name" of up to 40 letters`)
	}
	can := func(d *settings.Def, v string) bool {
		return slices.ContainsFunc(d.Options, func(o settings.Option) bool { return o.Value == v })
	}
	if s.Theme != "" && !can(soundDef("sound.theme"), s.Theme) {
		return s, fmt.Errorf("there is no sound theme %q", s.Theme)
	}
	for _, when := range slices.Sorted(maps.Keys(s.Sounds)) {
		d, v := soundDef("sound."+when), s.Sounds[when]
		if d == nil || !slices.Contains(face.Moments, when) {
			return s, fmt.Errorf("there is no sound for %q. There are %s", when, strings.Join(face.Moments, ", "))
		}
		if !settings.OwnSound(v) && !can(d, v) {
			return s, fmt.Errorf("%q is no sound for %q", v, when)
		}
	}
	if s.Theme == "" && len(s.Sounds) == 0 {
		return s, errors.New("there is no sound in it")
	}
	return s, nil
}

// itemOf checks one of the library, and says what it is.
func itemOf(k face.Pack) (face.Item, error) {
	if k.Kind != "sounds" {
		return k.Item()
	}
	if !settings.OwnFace(k.ID) {
		return face.Item{}, errors.New("its id has to be own- and then small letters, numbers and dashes")
	}
	s, err := readSet(k.Doc)
	if err != nil {
		return face.Item{}, err
	}
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return face.Item{Kind: "sounds", Name: s.Name, Version: hex.EncodeToString(sum[:6])}, nil
}

// wants are the settings it is made of.
func (s tuneset) wants() map[string]any {
	out := map[string]any{}
	if s.Theme != "" {
		out["sound.theme"] = s.Theme
	}
	for when, v := range s.Sounds {
		out["sound."+when] = v
	}
	return out
}

func soundsOn(s *web.State) map[string]any {
	out := map[string]any{}
	for _, g := range s.Groups {
		for _, d := range g.Settings {
			if soundDef(d.Key) != nil {
				out[d.Key] = d.Value
			}
		}
	}
	return out
}

// on is what to set on a device that has these sounds now, so that it has this set. What the one before it named, and
// this one does not, goes back to how it began. So do sounds of the owner's own when the set is a whole theme.
func (s tuneset) on(has map[string]any, before *tuneset) map[string]any {
	out := s.wants()
	maps.DeleteFunc(out, func(k string, _ any) bool { _, is := has[k]; return !is })
	for k, is := range has {
		if _, named := out[k]; named || k == "sound.theme" {
			continue
		}
		was := false
		if before != nil {
			_, was = before.wants()[k]
		}
		if v, _ := is.(string); was || s.Theme != "" && settings.OwnSound(v) {
			out[k] = soundDef(k).Default
		}
	}
	return out
}

// fits says whether a device sounds like it.
func (s tuneset) fits(has map[string]any) bool {
	n := 0
	for k, v := range s.wants() {
		if is, there := has[k]; there {
			if n++; is != v {
				return false
			}
		}
	}
	return n > 0
}

// exhibitSet is a set of the gallery, or one that comes with Igor, as one of the owner's. Its sounds are kept with theirs.
func (p *Panel) exhibitSet(ctx context.Context, id string) (s tuneset, err error) {
	x, ok := p.exhibit("sounds", id)
	if !ok {
		return s, errLike
	}
	s = tuneset{Igor: 1, Name: x.Name, Sounds: map[string]string{}}
	s.Theme, _ = x.Set["sound.theme"].(string)
	for _, when := range slices.Sorted(maps.Keys(x.Sounds)) {
		b, err := p.exhibited(ctx, "sounds", id, x.Sounds[when])
		if err != nil {
			return s, err
		}
		if s.Sounds[when], err = p.sung(x.Name+": "+strings.TrimSuffix(x.Sounds[when], ".wav"), b); err != nil {
			return s, err
		}
	}
	if len(x.Sounds) > 0 {
		p.tuned(ctx)
	}
	return s, nil
}

func (l *library) wavAt(id string) string { return filepath.Join(l.dir, "sounds", id+".wav") }

// hold keeps the sounds of a set beside its versions, so that an older one can come back after a sound was deleted. One
// that was deleted is among the owner's again.
func (p *Panel) hold(ctx context.Context, k face.Pack) error {
	if k.Kind != "sounds" {
		return nil
	}
	s, err := readSet(k.Doc)
	if err != nil {
		return err
	}
	back := false
	for _, when := range slices.Sorted(maps.Keys(s.Sounds)) {
		id := s.Sounds[when]
		if !settings.OwnSound(id) {
			continue
		}
		at := p.library.wavAt(id)
		if b := p.tunes.wav(id); b != nil {
			if _, err := os.Stat(at); err == nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				return err
			}
			if err := settings.Write(at, b); err != nil {
				return err
			}
			continue
		}
		b, err := os.ReadFile(at)
		if err != nil {
			return fmt.Errorf("the sound for %q is not among your sounds", when)
		}
		if _, err := p.sung(s.Name+": "+when, b); err != nil {
			return err
		}
		back = true
	}
	if back {
		p.tuned(ctx)
	}
	return nil
}

// sweep lets go of sounds that no version of a set has any more.
func (l *library) sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()
	used := map[string]bool{}
	for id, o := range l.all {
		if o.Kind != "sounds" {
			continue
		}
		for _, v := range o.Versions {
			s, err := l.setAt(id, v.V)
			if err != nil {
				return
			}
			for _, x := range s.Sounds {
				used[x] = true
			}
		}
	}
	all, _ := filepath.Glob(l.wavAt("own-*"))
	for _, at := range all {
		if !used[strings.TrimSuffix(filepath.Base(at), ".wav")] {
			_ = os.Remove(at)
		}
	}
}

// setAt is one version as it was kept.
func (l *library) setAt(id, v string) (s tuneset, err error) {
	var k face.Pack
	b, err := os.ReadFile(l.at(id, v))
	if err == nil {
		err = json.Unmarshal(b, &k)
	}
	if err != nil {
		return s, err
	}
	return readSet(k.Doc)
}

// needs is the name of a set that has this sound now, or "".
func (l *library) needs(sound string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range slices.Sorted(maps.Keys(l.all)) {
		if o := l.all[id]; o.Kind == "sounds" {
			if s, err := l.setAt(id, o.Versions[0].V); err == nil && slices.Contains(slices.Collect(maps.Values(s.Sounds)), sound) {
				return o.Name
			}
		}
	}
	return ""
}

// wear remembers what a device uses now; an empty id is for none of the owner's.
func (l *library) wear(device, id, v string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if was := l.worn[device]; was == (worn{id, v}) {
		return
	}
	if l.worn[device] = (worn{id, v}); id == "" {
		delete(l.worn, device)
	}
	_ = l.write()
}

// resound brings a device the newest version of the set it uses. One whose sounds were chosen otherwise since then is left alone.
func (p *Panel) resound(ctx context.Context, f Found) error {
	l := &p.library
	l.mu.Lock()
	is, o := l.worn[f.ID], l.all[l.worn[f.ID].ID]
	newest := ""
	if o != nil {
		newest = o.Versions[0].V
	}
	l.mu.Unlock()
	if is.ID == "" || newest == is.V {
		return nil
	}
	was, err := l.setAt(is.ID, is.V)
	if newest == "" || err != nil { // it, or what the device has of it, is not kept any more
		l.wear(f.ID, "", "")
		return nil
	}
	to, err := l.setAt(is.ID, newest)
	if err != nil {
		return err
	}
	s, err := p.whole(ctx, f)
	if err != nil {
		return err
	}
	has := soundsOn(s)
	if !was.fits(has) {
		l.wear(f.ID, "", "")
		return nil
	}
	p.tune(ctx, f, s.Sounds)
	b, err := p.ask(ctx, f, http.MethodPost, "/api/set", map[string]any{"set": to.on(has, &was)})
	if err != nil {
		return err
	}
	l.wear(f.ID, is.ID, newest)
	var bad map[string]string
	if json.Unmarshal(b, &bad) == nil && len(bad) > 0 {
		return errors.New("it did not take all of the sounds")
	}
	return nil
}

// resounded does that for all that use one, and answers what went wrong.
func (p *Panel) resounded(ctx context.Context, id string) (bad []string) {
	l := &p.library
	for _, f := range p.every() {
		l.mu.Lock()
		is := l.worn[f.ID].ID
		l.mu.Unlock()
		if is != "" && (id == "" || is == id) {
			if err := p.resound(ctx, f); err != nil {
				bad = append(bad, f.Name+": "+err.Error())
			}
		}
	}
	return bad
}

// outfit answers what to set on each of these devices so that they use a set, and remembers that they do.
func (p *Panel) outfit(ctx context.Context, id string, devices []string) (any, error) {
	l := &p.library
	var s tuneset
	var err error
	v := ""
	if o, ok := l.get(id); ok && o.Kind == "sounds" {
		v = o.Versions[0].V
		s, err = l.setAt(id, v)
	} else {
		s, err = p.exhibitSet(ctx, id)
		id = ""
	}
	if err != nil {
		return nil, err
	}
	sets, bad := map[string]map[string]any{}, map[string]string{}
	for _, d := range devices {
		f, ok := p.device(d)
		if !ok {
			bad[d] = "it is not in Home Assistant any more"
			continue
		}
		is, err := p.whole(ctx, f)
		if err != nil {
			bad[d] = err.Error()
			continue
		}
		var before *tuneset
		l.mu.Lock()
		if w := l.worn[d]; w.ID != "" {
			if was, err := l.setAt(w.ID, w.V); err == nil && was.fits(soundsOn(is)) {
				before = &was
			}
		}
		l.mu.Unlock()
		sets[d] = s.on(soundsOn(is), before)
		l.wear(d, id, v)
	}
	return map[string]any{"id": id, "set": s.wants(), "sets": sets, "bad": bad, "mine": p.sights()}, nil
}

// wave is the picture of one.
func (p *Panel) wave(id, v string) ([]byte, error) {
	k, err := p.library.pack(id, v)
	if err != nil {
		return nil, err
	}
	s, err := readSet(k.Doc)
	if err != nil {
		return nil, errLike
	}
	all := map[string][]byte{}
	for _, when := range face.Moments {
		is := s.Sounds[when]
		if is == "" && s.Theme != "" {
			is, _ = soundDef("sound." + when).Default.(string)
		}
		if is == "" || is == "none" || is == settings.AsTheme && s.Theme == "" {
			continue
		}
		b := p.samples(is)
		if b == nil {
			b = waves.Of(p.shelf, when, is, cmp.Or(s.Theme, "mechanical"))
		}
		if len(b) > 0 {
			all[when] = b
		}
	}
	return waves.Draw(s.Name, all, 1280, 800)
}

// samples are the samples of one of the owner's own sounds, also of one that only an older version has.
func (p *Panel) samples(id string) []byte {
	if !settings.OwnSound(id) {
		return nil
	}
	b := p.tunes.wav(id)
	if b == nil {
		b, _ = os.ReadFile(p.library.wavAt(id))
	}
	if len(b) < 44 {
		return nil
	}
	return b[44:]
}

// shared is a set the way the gallery has them: with files, and only what is the owner's own.
func (p *Panel) shared(k face.Pack) (face.Pack, error) {
	s, err := readSet(k.Doc)
	if err != nil {
		return k, err
	}
	out := face.Sounds{Igor: 1, Name: s.Name, Sounds: map[string]string{}}
	k.Files = map[string][]byte{}
	for when, id := range s.Sounds {
		if b := p.tunes.wav(id); b != nil {
			out.Sounds[when] = when + ".wav"
			k.Files[when+".wav"] = b
		}
	}
	if len(k.Files) == 0 {
		return k, errors.New("All of its sounds come with Igor, so there is nothing to share yet. Put a sound of your own in first.")
	}
	k.Doc, err = json.Marshal(out)
	return k, err
}
