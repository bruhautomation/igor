package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/igor/gallery"
	"github.com/bruhautomation/igor/internal/settings"
)

// The gallery comes with this app, so it is there without the internet. What was added to it on GitHub since then is
// listed in index.json there: that is looked at when somebody opens the library, at most once a day. A file is fetched
// when it is needed, and only taken when it is the one that the list says.

// exhibit is one thing of the gallery.
type exhibit struct {
	Kind    string            `json:"kind"`
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	By      string            `json:"by"`
	About   string            `json:"about"`
	License string            `json:"license"`
	Use     []string          `json:"use,omitempty"`
	Set     map[string]any    `json:"set,omitempty"`    // it comes with Igor, and these settings choose it
	Sounds  map[string]string `json:"sounds,omitempty"` // the file for each moment
	Shot    string            `json:"shot,omitempty"`
	Files   map[string]piece  `json:"files"`
	New     bool              `json:"new,omitempty"` // it was added after this app was made
}

type piece struct {
	Sum  string `json:"sum"`
	Size int64  `json:"size"`
}

// mostPiece is how large a file of the gallery can be.
const mostPiece = 8 << 20

type exhibition struct {
	mu  sync.Mutex
	all []exhibit
	at  time.Time  // when GitHub was asked last
	one sync.Mutex // one file at a time
}

func listing(b []byte) ([]exhibit, error) {
	var is struct {
		Igor  int
		Items []exhibit
	}
	if err := json.Unmarshal(b, &is); err != nil {
		return nil, err
	}
	if is.Igor != 1 {
		return nil, errors.New("the gallery is made for a newer Igor Hub")
	}
	return slices.DeleteFunc(is.Items, func(x exhibit) bool {
		bad := shelves[x.Kind][0] == "" || !plainName(x.ID)
		for n, f := range x.Files {
			bad = bad || !plainName(n) || len(f.Sum) != 64 || strings.Trim(f.Sum, "0123456789abcdef") != "" || f.Size > mostPiece
		}
		return bad
	}), nil
}

func plainName(n string) bool { return fs.ValidPath(n) && !strings.Contains(n, "/") && n != "." }

func bundled() []exhibit {
	b, _ := gallery.All.ReadFile("index.json")
	all, _ := listing(b)
	return all
}

func (p *Panel) exhibits() []exhibit {
	g := &p.exhibition
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.all == nil {
		g.all = bundled()
		if b, err := os.ReadFile(filepath.Join(p.Dir, "gallery", "index.json")); err == nil && p.Gallery != "" {
			g.more(b)
		}
	}
	return g.all
}

// more takes a list of GitHub's; g.mu is held.
func (g *exhibition) more(b []byte) error {
	all, err := listing(b)
	if err != nil {
		return err
	}
	here := bundled()
	out := slices.Clone(here)
	for _, x := range all { // what comes with this app stays as it is: it fits this version
		if !slices.ContainsFunc(here, func(y exhibit) bool { return y.Kind == x.Kind && y.ID == x.ID }) && x.Set == nil {
			x.New = true
			out = append(out, x)
		}
	}
	g.all = out
	return nil
}

func (p *Panel) fetch(ctx context.Context, name string, most int64) ([]byte, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(p.Gallery, "/")+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, errors.New("GitHub does not answer")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("it is too large")
	}
	return b, err
}

// news asks GitHub what there is, when that was not done today.
func (p *Panel) news(ctx context.Context) error {
	g := &p.exhibition
	p.exhibits()
	g.mu.Lock()
	rest := p.Gallery == "" || time.Since(g.at) < 24*time.Hour
	if !rest {
		g.at = time.Now()
	}
	g.mu.Unlock()
	if rest {
		return nil
	}
	b, err := p.fetch(ctx, "index.json", 4<<20)
	if err != nil {
		g.mu.Lock()
		g.at = time.Now().Add(-23*time.Hour - 50*time.Minute) // again in ten minutes
		g.mu.Unlock()
		return err
	}
	g.mu.Lock()
	err = g.more(b)
	g.mu.Unlock()
	if err == nil {
		if err = os.MkdirAll(filepath.Join(p.Dir, "gallery"), 0o755); err == nil {
			err = settings.Write(filepath.Join(p.Dir, "gallery", "index.json"), b)
		}
	}
	return err
}

func (p *Panel) exhibit(kind, id string) (exhibit, bool) {
	all := p.exhibits()
	i := slices.IndexFunc(all, func(x exhibit) bool { return x.Kind == kind && x.ID == id })
	if i < 0 {
		return exhibit{}, false
	}
	return all[i], true
}

// exhibited is a file of one thing of the gallery.
func (p *Panel) exhibited(ctx context.Context, kind, id, name string) ([]byte, error) {
	x, ok := p.exhibit(kind, id)
	f, has := x.Files[name]
	if !ok || !has {
		return nil, errLike
	}
	at := path.Join(shelves[kind][0], id, name)
	right := func(b []byte) bool {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:]) == f.Sum
	}
	if b, err := gallery.All.ReadFile(at); err == nil && !x.New {
		return b, nil
	}
	kept := filepath.Join(p.Dir, "gallery", f.Sum)
	if b, err := os.ReadFile(kept); err == nil && right(b) {
		return b, nil
	}
	if p.Gallery == "" {
		return nil, errLike
	}
	p.exhibition.one.Lock()
	defer p.exhibition.one.Unlock()
	b, err := p.fetch(ctx, at, f.Size)
	if err != nil {
		return nil, err
	}
	if !right(b) {
		return nil, errors.New("GitHub has another one by now. Open the library again tomorrow")
	}
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		return nil, err
	}
	return b, settings.Write(kept, b)
}
