package panel

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/web"
)

// The library is every face and theme of the owner's own, in one place. What is in the gallery and what comes with Igor
// never changes: changing one makes a copy, and the copy is theirs. Changing a copy changes it on every device that has
// it, and what it was before is kept. The devices have copies of what is here, so that they need nobody to draw it.

const (
	mostKept  = 12  // versions of each
	mostOwned = 200 // things in the library
)

// owned is one of them.
type owned struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Use      []string  `json:"use,omitempty"`
	From     string    `json:"from,omitempty"`     // what it was made from, in the gallery
	Pristine bool      `json:"pristine,omitempty"` // it is still what the gallery has
	Versions []version `json:"versions"`           // the newest first
	// Lead says that the newest version was made here, so devices that have an older one are to get it. One that was
	// changed on a device, by somebody who goes there directly, is taken in and goes nowhere by itself.
	Lead bool `json:"lead,omitempty"`
}

type version struct {
	V    string    `json:"v"`
	As   []string  `json:"as,omitempty"` // what devices with an older Igor call it
	At   time.Time `json:"at"`
	Note string    `json:"note,omitempty"`
}

func (v version) is(s string) bool { return v.V == s || slices.Contains(v.As, s) }

type library struct {
	mu    sync.Mutex
	dir   string
	all   map[string]*owned
	gone  map[string]bool // versions that were deleted here: a device that was away still has them
	asked map[string]time.Time
	on    map[string]map[string]string // by device: what it has, and which version of it
	worn  map[string]worn              // by device: the set of sounds it uses
}

var errGone = errors.New("there is nothing like that in the library")

func (l *library) open(dir string) error {
	l.dir, l.all, l.gone = dir, map[string]*owned{}, map[string]bool{}
	l.asked, l.on, l.worn = map[string]time.Time{}, map[string]map[string]string{}, map[string]worn{}
	b, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var is struct {
		All  []*owned
		Gone []string
		Worn map[string]worn
	}
	if err == nil {
		err = json.Unmarshal(b, &is)
	}
	for _, o := range is.All {
		if settings.OwnFace(o.ID) && len(o.Versions) > 0 {
			l.all[o.ID] = o
		}
	}
	maps.Copy(l.worn, is.Worn)
	for _, v := range is.Gone {
		l.gone[v] = true
	}
	return err
}

// write has l.mu.
func (l *library) write() error {
	all := slices.SortedFunc(maps.Values(l.all), func(a, b *owned) int { return cmp.Compare(a.ID, b.ID) })
	b, err := json.Marshal(map[string]any{"all": all, "gone": slices.Sorted(maps.Keys(l.gone)), "worn": l.worn})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	return settings.Write(filepath.Join(l.dir, "library.json"), b)
}

func (l *library) at(id, v string) string { return filepath.Join(l.dir, id, v+".json") }

// take keeps a pack as the newest version. lead is for one that was made here.
func (l *library) take(k face.Pack, from, note string, pristine, lead bool) (string, error) {
	it, err := itemOf(k)
	if err != nil {
		return "", err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	o := l.all[k.ID]
	if o == nil {
		if len(l.all) >= mostOwned {
			return "", fmt.Errorf("there are %d in your library already. Delete one first", mostOwned)
		}
		o = &owned{ID: k.ID, Kind: it.Kind}
	} else if o.Kind != it.Kind {
		return "", fmt.Errorf("there is a %s with that id already", o.Kind)
	}
	b, err := json.Marshal(k)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(l.dir, k.ID), 0o755); err != nil {
		return "", err
	}
	if err := settings.Write(l.at(k.ID, it.Version), b); err != nil {
		return "", err
	}
	new := version{V: it.Version, At: time.Now().UTC().Truncate(time.Second), Note: note}
	for _, v := range o.Versions {
		if v.V == new.V {
			new.As = v.As
		}
	}
	o.Name, o.Use, o.Pristine, o.Lead = it.Name, it.Use, pristine, lead
	if from != "" {
		o.From = from
	}
	o.Versions = append([]version{new}, slices.DeleteFunc(o.Versions, func(v version) bool { return v.V == new.V })...)
	for len(o.Versions) > mostKept {
		last := o.Versions[len(o.Versions)-1]
		_ = os.Remove(l.at(k.ID, last.V))
		o.Versions = o.Versions[:len(o.Versions)-1]
	}
	l.all[k.ID] = o
	return it.Version, l.write()
}

// get is one of them, as a copy.
func (l *library) get(id string) (o owned, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if is := l.all[id]; is != nil {
		o = *is
		o.Versions = slices.Clone(is.Versions)
		return o, true
	}
	return o, false
}

// pack is one as it is now, or as it was.
func (l *library) pack(id, v string) (k face.Pack, err error) {
	o, ok := l.get(id)
	if !ok {
		return k, errGone
	}
	if v == "" {
		v = o.Versions[0].V
	} else if !slices.ContainsFunc(o.Versions, func(x version) bool { return x.V == v }) {
		return k, errors.New("that version is not kept any more")
	}
	b, err := os.ReadFile(l.at(id, v))
	if err == nil {
		err = json.Unmarshal(b, &k)
	}
	return k, err
}

func (l *library) drop(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	o := l.all[id]
	if o == nil {
		return errGone
	}
	for _, v := range o.Versions {
		for _, n := range append(v.As, v.V) {
			l.gone[id+" "+n] = true
		}
	}
	delete(l.all, id)
	return errors.Join(l.write(), os.RemoveAll(filepath.Join(l.dir, id)))
}

// free is an id like this one that nothing has.
func (l *library) free(id string) string {
	id = strings.TrimRight(id[:min(len(id), 34)], "-")
	l.mu.Lock()
	defer l.mu.Unlock()
	for n, is := 1, id; ; n++ {
		if n > 1 {
			is = fmt.Sprint(id, "-", n)
		}
		taken := l.all[is] != nil
		for _, has := range l.on {
			taken = taken || has[is] != ""
		}
		if !taken {
			return is
		}
	}
}

// screens are the devices that can have faces at all.
func (p *Panel) every() []Found {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.SortedFunc(maps.Values(p.known), func(a, b Found) int { return cmp.Compare(a.ID, b.ID) })
}

// gather looks at what the devices have: what is new to the library is taken in, and what is older than what was made
// here is brought up to date.
func (p *Panel) gather(ctx context.Context) {
	l := &p.library
	var wg sync.WaitGroup
	var mu sync.Mutex
	found := map[string]map[string]face.Item{}
	all := p.every()
	for _, f := range all {
		wg.Go(func() {
			ctx, done := context.WithTimeout(ctx, 4*time.Second)
			defer done()
			var has map[string]face.Item
			b, err := p.ask(ctx, f, "GET", "/api/own", nil)
			if err != nil || json.Unmarshal(b, &has) != nil {
				return
			}
			mu.Lock()
			found[f.ID] = has
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, f := range all { // one after the other: two may have the same
		has, is := found[f.ID]
		if !is {
			continue
		}
		on := map[string]string{}
		for _, id := range slices.Sorted(maps.Keys(has)) {
			if v := p.adopt(ctx, f, id, has[id].Version); v != "" {
				on[id] = v
			}
		}
		l.mu.Lock()
		l.on[f.ID] = on
		l.mu.Unlock()
	}
	p.spread(ctx, "")
	p.resounded(ctx, "")
}

// adopt answers which version of the library a device has, and takes it in when it is in there not yet.
func (p *Panel) adopt(ctx context.Context, f Found, id, v string) string {
	l := &p.library
	known := func(v string) string {
		if o, ok := l.get(id); ok {
			for _, x := range o.Versions {
				if x.is(v) {
					return x.V
				}
			}
		}
		return ""
	}
	if is := known(v); is != "" && v != "" {
		return is
	}
	l.mu.Lock()
	gone := l.gone[id+" "+v]
	l.mu.Unlock()
	if gone {
		_, _ = p.ask(ctx, f, "POST", "/api/own", face.Pack{ID: id})
		return ""
	}
	k, err := p.held(ctx, f, id)
	if err != nil || k.ID != id {
		return ""
	}
	it, err := k.Item()
	if err != nil {
		return ""
	}
	if known(it.Version) == "" {
		from, pristine := strings.TrimPrefix(id, "own-"), false
		if g, err := p.brought(ctx, k.Kind, from, id); err != nil {
			from = ""
		} else if is, err := g.Item(); err == nil {
			pristine = is.Version == it.Version
		}
		if _, err := l.take(k, from, "From "+f.Name, pristine, false); err != nil {
			return ""
		}
	}
	if v != it.Version && v != "" { // an older Igor counts otherwise
		l.mu.Lock()
		for i := range l.all[id].Versions {
			if x := &l.all[id].Versions[i]; x.V == it.Version && !x.is(v) {
				x.As = append(x.As, v)
			}
		}
		_ = l.write()
		l.mu.Unlock()
	}
	return it.Version
}

// spread brings the newest version of one, or of all, to the devices that have an older one. It answers what went wrong.
func (p *Panel) spread(ctx context.Context, only string) (bad []string) {
	l := &p.library
	for _, f := range p.every() {
		l.mu.Lock()
		old := map[string]bool{}
		for id, v := range l.on[f.ID] {
			if o := l.all[id]; o != nil && o.Lead && o.Versions[0].V != v && (only == "" || id == only) {
				old[id] = true
			}
		}
		l.mu.Unlock()
		for _, id := range slices.Sorted(maps.Keys(old)) {
			if err := p.hang(ctx, f, id); err != nil {
				bad = append(bad, f.Name+": "+err.Error())
			}
		}
	}
	return bad
}

// hang puts one of the library on a device. A device that is full first lets go of one it does not use.
func (p *Panel) hang(ctx context.Context, f Found, id string) error {
	k, err := p.library.pack(id, "")
	if err != nil {
		return err
	}
	it, err := k.Item()
	if err != nil {
		return err
	}
	p.room(ctx, f, id)
	if _, err := p.ask(ctx, f, "POST", "/api/own", k); err != nil {
		var said refused
		if errors.As(err, &said) && p.behind(ctx, f) {
			return errors.New("its Igor is older than this. Update it first")
		}
		return err
	}
	l := &p.library
	l.mu.Lock()
	if l.on[f.ID] == nil {
		l.on[f.ID] = map[string]string{}
	}
	l.on[f.ID][id] = it.Version
	l.mu.Unlock()
	return nil
}

// whole is a device with all of its settings, also those that do not matter as the others are set.
func (p *Panel) whole(ctx context.Context, f Found) (*web.State, error) {
	b, err := p.ask(ctx, f, http.MethodGet, "/api/state?all=1", nil)
	if err != nil {
		return nil, err
	}
	is := &web.State{}
	return is, json.Unmarshal(b, is)
}

func (p *Panel) behind(ctx context.Context, f Found) bool {
	s, err := p.whole(ctx, f)
	return err == nil && p.Version != "" && s.Version != p.Version
}

// chosen are the faces and themes a device uses, and by which settings.
func chosen(s *web.State) map[string][]string {
	out := map[string][]string{}
	for _, g := range s.Groups {
		for _, d := range g.Settings {
			if v, _ := d.Value.(string); slices.Contains(lookKeys, d.Key) && settings.OwnFace(v) {
				out[v] = append(out[v], d.Key)
			}
		}
	}
	return out
}

// lookKeys are the settings that can have one of the owner's own.
var lookKeys = []string{"home.style", "saver.kind", "night.saver", "look.theme"}

func (p *Panel) room(ctx context.Context, f Found, id string) {
	l := &p.library
	l.mu.Lock()
	has := maps.Clone(l.on[f.ID])
	l.mu.Unlock()
	if len(has) < face.Most || has[id] != "" {
		return
	}
	s, err := p.whole(ctx, f)
	if err != nil {
		return
	}
	used := chosen(s)
	for _, old := range slices.Sorted(maps.Keys(has)) {
		if len(used[old]) > 0 {
			continue
		}
		if _, err := p.ask(ctx, f, "POST", "/api/own", face.Pack{ID: old}); err == nil { // the library still has it
			l.mu.Lock()
			delete(l.on[f.ID], old)
			l.mu.Unlock()
			return
		}
	}
}

// brought is one of the gallery, ready to be put on a device under this id.
func (p *Panel) brought(ctx context.Context, kind, from, id string) (k face.Pack, err error) {
	if kind != "face" && kind != "theme" {
		return k, errLike
	}
	doc, err := p.exhibited(ctx, kind, from, shelves[kind][1])
	if err != nil {
		return k, err
	}
	k = face.Pack{Kind: kind, ID: id, Doc: doc}
	if kind == "face" {
		for _, n := range face.Named(doc) {
			b, err := p.exhibited(ctx, kind, from, n)
			if err != nil {
				return k, err
			}
			if k.Files == nil {
				k.Files = map[string][]byte{}
			}
			k.Files[n] = b
		}
	}
	return k, nil
}

// retitled gives a face or a theme another name, and leaves the rest of it as it is written.
func retitled(doc json.RawMessage, name string) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(doc))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("that is no face and no theme")
	}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		if k == "name" {
			n, _ := json.Marshal(name)
			end := int(d.InputOffset())
			return slices.Concat(doc[:end-len(v)], n, doc[end:]), nil
		}
	}
	return nil, errors.New("it has no name")
}

func nameIn(doc json.RawMessage) string {
	var is struct{ Name string }
	_ = json.Unmarshal(doc, &is)
	return is.Name
}

var letters = regexp.MustCompile(`[^a-z0-9]+`)

// idFor makes an id of a name.
func (l *library) idFor(name string) string {
	s := strings.Trim(letters.ReplaceAllString(strings.ToLower(name), "-"), "-")
	return l.free("own-" + cmp.Or(s, "look"))
}

// mine is what a copy is called.
func mine(name string) string {
	if strings.HasPrefix(name, "My ") {
		return name
	}
	r := []rune("My " + name)
	return string(r[:min(len(r), 40)])
}

// copied makes one that is the owner's: of the gallery, of what comes with Igor, or of another one of theirs.
func (p *Panel) copied(ctx context.Context, kind, of, name string) (string, error) {
	l := &p.library
	var k face.Pack
	var err error
	from := of
	if settings.OwnFace(of) {
		o, _ := l.get(of)
		k, err = l.pack(of, "")
		from = o.From
	} else if kind == "sounds" {
		var s tuneset
		if s, err = p.exhibitSet(ctx, of); err == nil {
			k.Kind = kind
			k.Doc, err = json.Marshal(s)
		}
	} else {
		k, err = p.brought(ctx, kind, of, "")
	}
	if err != nil {
		return "", err
	}
	if name == "" {
		name = mine(nameIn(k.Doc))
	}
	if k.Doc, err = retitled(k.Doc, name); err != nil {
		return "", err
	}
	k.ID = l.idFor(name)
	if err = p.hold(ctx, k); err != nil {
		return "", err
	}
	_, err = l.take(k, from, "Copied", false, true)
	return k.ID, err
}

// put is a change that came from the page or another app. What is as the gallery has it stays so: then the change is in a
// copy, and id is another one.
func (p *Panel) put(ctx context.Context, k face.Pack, note string) (id string, err error) {
	l := &p.library
	if _, err := itemOf(k); err != nil {
		return "", err
	}
	if err := p.hold(ctx, k); err != nil {
		return "", err
	}
	if o, ok := l.get(k.ID); ok && o.Pristine {
		was, err := l.pack(k.ID, "")
		if err != nil {
			return "", err
		}
		a, _ := was.Item()
		if b, _ := k.Item(); a.Version == b.Version {
			return k.ID, nil
		}
		if nameIn(k.Doc) == o.Name {
			if k.Doc, err = retitled(k.Doc, mine(o.Name)); err != nil {
				return "", err
			}
		}
		k.ID = l.free(k.ID)
		_, err = l.take(k, o.From, note, false, true)
		return k.ID, err
	}
	_, err = l.take(k, "", note, false, true)
	return k.ID, err
}

// fetched is one of the gallery as it is, in the library. When the id belongs to a copy that was changed, another is taken.
func (p *Panel) fetched(ctx context.Context, kind, from string) (string, error) {
	l := &p.library
	id := "own-" + from
	k, err := p.brought(ctx, kind, from, id)
	if err != nil {
		return "", err
	}
	it, err := k.Item()
	if err != nil {
		return "", err
	}
	l.mu.Lock()
	for _, o := range l.all { // it is here already
		if o.Pristine && o.From == from && o.Kind == kind {
			id = o.ID
		}
	}
	was := l.all[id]
	same := was != nil && was.Pristine && was.Versions[0].V == it.Version
	other := was != nil && !was.Pristine
	l.mu.Unlock()
	if same {
		return id, nil
	}
	if other {
		id = l.free(id)
	}
	k.ID = id
	_, err = l.take(k, from, "From the gallery", true, true)
	return id, err
}

// moved has the settings of a device that chose one thing choose another.
func (p *Panel) moved(ctx context.Context, f Found, from, to string) error {
	s, err := p.whole(ctx, f)
	if err != nil {
		return err
	}
	set := map[string]any{}
	for _, k := range chosen(s)[from] {
		set[k] = to
	}
	if len(set) == 0 {
		return nil
	}
	_, err = p.ask(ctx, f, "POST", "/api/set", map[string]any{"set": set})
	return err
}

// renewed brings a device what was changed here while it was away.
func (p *Panel) renewed(ctx context.Context, f Found, has map[string]face.Item) {
	l := &p.library
	for id, it := range has {
		o, ok := l.get(id)
		if ok && o.Lead && !o.Versions[0].is(it.Version) && slices.ContainsFunc(o.Versions, func(v version) bool { return v.is(it.Version) }) {
			_ = p.hang(ctx, f, id)
		}
	}
}

// sight is one of them as the page gets it: on are the devices that have it.
type sight struct {
	owned
	On  []string       `json:"on"`
	Set map[string]any `json:"wants,omitempty"` // of a set of sounds: what a device has that uses it
}

func (p *Panel) sights() []sight {
	l := &p.library
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []sight{}
	for _, id := range slices.Sorted(maps.Keys(l.all)) {
		s := sight{owned: *l.all[id], On: []string{}}
		for _, f := range slices.Sorted(maps.Keys(l.on)) {
			if l.on[f][id] != "" {
				s.On = append(s.On, f)
			}
		}
		if s.Kind == "sounds" {
			for _, f := range slices.Sorted(maps.Keys(l.worn)) {
				if l.worn[f].ID == id {
					s.On = append(s.On, f)
				}
			}
			if t, err := l.setAt(id, s.Versions[0].V); err == nil {
				s.Set = t.wants()
			}
		}
		out = append(out, s)
	}
	return out
}

// shelving is the library for the page, and for other apps.
func (p *Panel) shelving(mux *http.ServeMux) {
	l := &p.library
	no := func(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusUnprocessableEntity) }
	type asked struct {
		Kind    string          `json:"kind"`
		ID      string          `json:"id"`
		Name    string          `json:"name"`
		Doc     json.RawMessage `json:"doc"`
		Back    string          `json:"back"` // the version that is to come back
		Gone    bool            `json:"gone"`
		Devices []string        `json:"devices"`
		As      string          `json:"as"` // home or screensaver
	}
	on := func(path string, do func(ctx context.Context, q asked) (any, error)) {
		mux.HandleFunc("POST /api/library/"+path, func(w http.ResponseWriter, r *http.Request) {
			var q asked
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q) != nil {
				http.Error(w, "That could not be read.", http.StatusBadRequest)
				return
			}
			out, err := do(r.Context(), q)
			if err != nil {
				no(w, err)
				return
			}
			answer(w, out)
		})
	}
	mux.HandleFunc("GET /api/library", func(w http.ResponseWriter, r *http.Request) {
		var wg sync.WaitGroup
		wg.Go(func() { p.gather(r.Context()) })
		out := map[string]any{}
		if err := p.news(r.Context()); err != nil {
			out["away"] = err.Error()
		}
		wg.Wait()
		out["gallery"], out["mine"] = p.exhibits(), p.sights()
		answer(w, out)
	})
	mux.HandleFunc("GET /api/library/{id}", func(w http.ResponseWriter, r *http.Request) {
		k, err := l.pack(r.PathValue("id"), r.URL.Query().Get("v"))
		if err != nil {
			no(w, err)
			return
		}
		answer(w, map[string]any{"kind": k.Kind, "id": k.ID, "doc": k.Doc, "files": slices.Sorted(maps.Keys(k.Files))})
	})
	// One of them as a folder of the gallery, to give to somebody or to share.
	mux.HandleFunc("GET /api/library/{id}/folder.zip", func(w http.ResponseWriter, r *http.Request) {
		k, err := l.pack(r.PathValue("id"), "")
		if err != nil {
			no(w, err)
			return
		}
		if k.Kind == "sounds" {
			if k, err = p.shared(k); err != nil {
				no(w, err)
				return
			}
		}
		at := strings.TrimPrefix(k.ID, "own-")
		var doc bytes.Buffer
		_ = json.Indent(&doc, k.Doc, "", "  ")
		doc.WriteByte('\n')
		about, _ := json.MarshalIndent(map[string]string{"name": nameIn(k.Doc), "by": "", "about": "", "license": "CC0-1.0"}, "", "  ")
		k.Files = maps.Clone(k.Files)
		if k.Files == nil {
			k.Files = map[string][]byte{}
		}
		k.Files[shelves[k.Kind][1]], k.Files["about.json"] = doc.Bytes(), append(about, '\n')
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, n := range slices.Sorted(maps.Keys(k.Files)) {
			if f, err := z.Create(at + "/" + n); err == nil {
				_, _ = f.Write(k.Files[n])
			}
		}
		_ = z.Close()
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+at+`.zip"`)
		_, _ = w.Write(b.Bytes())
	})
	// What a set of sounds looks like.
	mux.HandleFunc("GET /api/library/{id}/picture.png", func(w http.ResponseWriter, r *http.Request) {
		b, err := p.wave(r.PathValue("id"), r.URL.Query().Get("v"))
		if err != nil {
			no(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	})
	on("copy", func(ctx context.Context, q asked) (any, error) {
		id, err := p.copied(ctx, q.Kind, q.ID, strings.TrimSpace(q.Name))
		return map[string]any{"id": id, "mine": p.sights()}, err
	})
	on("save", func(ctx context.Context, q asked) (any, error) {
		o, ok := l.get(q.ID)
		if !ok {
			return nil, errGone
		}
		if q.Gone {
			p.mu.Lock()
			all := maps.Clone(p.known)
			p.mu.Unlock()
			l.mu.Lock()
			var has []string
			for f, x := range l.on {
				if x[q.ID] != "" {
					has = append(has, f)
				}
			}
			l.mu.Unlock()
			for _, f := range has {
				if s, err := p.whole(ctx, all[f]); err == nil && len(chosen(s)[q.ID]) > 0 {
					return nil, fmt.Errorf("%s uses it. Choose something else there first", all[f].Name)
				}
			}
			for _, f := range has {
				if _, err := p.ask(ctx, all[f], http.MethodPost, "/api/own", face.Pack{ID: q.ID}); err == nil {
					l.mu.Lock()
					delete(l.on[f], q.ID)
					l.mu.Unlock()
				}
			}
			err := l.drop(q.ID)
			l.sweep()
			return map[string]any{"mine": p.sights()}, err
		}
		k, err := l.pack(q.ID, q.Back)
		if err != nil {
			return nil, err
		}
		note := "Changed"
		if q.Back != "" {
			note = "Brought back"
		}
		if len(q.Doc) > 0 {
			k.Doc = q.Doc
			if k.Kind == "face" { // it keeps the files that it still names
				k.Files = maps.Clone(k.Files)
				names := face.Named(k.Doc)
				maps.DeleteFunc(k.Files, func(n string, _ []byte) bool { return !slices.Contains(names, n) })
			}
		}
		if n := strings.TrimSpace(q.Name); n != "" && n != nameIn(k.Doc) {
			if k.Doc, err = retitled(k.Doc, n); err != nil {
				return nil, err
			}
			if note == "Changed" && len(q.Doc) == 0 {
				note = "Renamed, it was " + o.Name
			}
		}
		id, err := p.put(ctx, k, note)
		if err != nil {
			return nil, err
		}
		if k.Kind == "sounds" {
			l.sweep()
			return map[string]any{"id": id, "bad": p.resounded(ctx, id), "mine": p.sights()}, nil
		}
		return map[string]any{"id": id, "bad": p.spread(ctx, id), "mine": p.sights()}, nil
	})
	// It brings one to devices, and answers what to set there so that they use it.
	on("use", func(ctx context.Context, q asked) (any, error) {
		id := q.ID
		if q.Kind == "sounds" {
			return p.outfit(ctx, id, q.Devices)
		}
		if !settings.OwnFace(id) {
			var err error
			if id, err = p.fetched(ctx, q.Kind, q.ID); err != nil {
				return nil, err
			}
		}
		k, err := l.pack(id, "")
		if err != nil {
			return nil, err
		}
		bad := map[string]string{}
		for _, d := range q.Devices {
			f, ok := p.device(d)
			if !ok {
				bad[d] = "it is not in Home Assistant any more"
			} else if err := p.hang(ctx, f, id); err != nil {
				bad[d] = err.Error()
			}
		}
		set := map[string]any{}
		switch {
		case k.Kind == "theme":
			t, err := face.ReadTheme(k.Doc)
			if err != nil {
				return nil, err
			}
			maps.Copy(set, t.Settings)
			set["look.theme"] = id
		case q.As == "screensaver":
			set["saver.kind"] = id
		default:
			set["home.style"] = id
		}
		return map[string]any{"id": id, "set": set, "bad": bad, "mine": p.sights()}, nil
	})
	mux.HandleFunc("GET /api/gallery", func(w http.ResponseWriter, _ *http.Request) { answer(w, map[string]any{"gallery": p.exhibits()}) })
	mux.HandleFunc("GET /api/gallery/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		x, ok := p.exhibit(kind, r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := p.exhibited(r.Context(), kind, x.ID, shelves[kind][1])
		if err != nil && x.Set == nil {
			no(w, err)
			return
		}
		out := map[string]any{}
		if x.Set != nil {
			out["set"] = x.Set
		}
		if kind == "panel" {
			out["text"] = string(b)
		} else if err == nil {
			out["doc"] = json.RawMessage(b)
		}
		answer(w, out)
	})
	mux.HandleFunc("GET /api/gallery/{kind}/{id}/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		kind := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".wav": "audio/wav"}[filepath.Ext(name)]
		b, err := p.exhibited(r.Context(), r.PathValue("kind"), r.PathValue("id"), name)
		if kind == "" || err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(b)
	})
	// A set of sounds of the gallery comes to every device, and the answer is which setting is for which of them.
	mux.HandleFunc("POST /api/gallery/sounds/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		x, ok := p.exhibit("sounds", id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		s, err := p.exhibitSet(r.Context(), id)
		if err != nil {
			no(w, err)
			return
		}
		answer(w, map[string]any{"name": x.Name, "set": s.wants()})
	})
}
