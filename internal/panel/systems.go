package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/update"
)

// An Igor OS is large and there is one for every model, so this app carries only the list of them, systems.txt. The file
// for a device is fetched from GitHub when somebody updates it. The list on GitHub can be newer than this app: an Igor OS is
// signed by hand, after the version it belongs to is out. It is looked at only while a device here waits for one. Nothing
// in the list has to be believed: a device takes only what is signed with Igor's key, see internal/update.

// far is an Igor OS on GitHub.
type far struct{ version, sum, url string }

const (
	listFile    = "systems.txt"
	mostSystem  = 400 << 20     // as much as a device takes
	asksAgain   = 6 * time.Hour // for the list
	fetching    = "fetching"    // what a device is waiting for
	sending     = "sending"
	partOfAFile = "igor-os-*.part"
)

var (
	fullNumber = regexp.MustCompile(`^\d{1,5}(\.\d{1,5}){2,3}$`)
	oneSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// systemList reads lines of <device> <full number> <sha256> <address>.
func systemList(b []byte) (map[string]far, error) {
	all := map[string]far{}
	for l := range strings.Lines(string(b)) {
		w := strings.Fields(l)
		if len(w) == 0 || strings.HasPrefix(w[0], "#") {
			continue
		}
		if len(w) != 4 || !fullNumber.MatchString(w[1]) || !oneSum.MatchString(w[2]) || !strings.HasPrefix(w[3], "https://") {
			return nil, fmt.Errorf("not a line for an Igor OS: %q", strings.TrimSpace(l))
		}
		if f, ok := all[w[0]]; !ok || update.Newer(w[1], f.version) {
			all[w[0]] = far{w[1], w[2], w[3]}
		}
	}
	return all, nil
}

// onGitHub is the Igor OS for a kind of device that can be fetched.
func (p *Panel) onGitHub(device string) (far, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f, ok := p.systems[device]
	return f, ok
}

// relist looks at GitHub's list, not often. It answers whether there was something new in it.
func (p *Panel) relist(ctx context.Context) bool {
	p.mu.Lock()
	if p.Systems == "" || time.Since(p.systemsAt) < asksAgain {
		p.mu.Unlock()
		return false
	}
	p.systemsAt = time.Now()
	p.mu.Unlock()
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	b, err := read(ctx, p.Systems, 1<<20)
	var all map[string]far
	if err == nil {
		all, err = systemList(b)
	}
	if err != nil {
		slog.Warn("The list of Igor OS could not be read", "err", err)
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	more := false
	for d, f := range all {
		// One that is newer than what this app knows of waits for the app that does.
		if update.Newer(f.version, p.systems[d].version) && !update.Newer(update.OSName(f.version), p.newOS) {
			p.systems[d], more = f, true
		}
	}
	return more
}

func get(ctx context.Context, url string) (io.ReadCloser, error) {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		slog.Warn("GitHub does not answer", "err", err)
		return nil, errors.New("GitHub does not answer")
	}
	if r.StatusCode != http.StatusOK {
		r.Body.Close()
		return nil, fmt.Errorf("GitHub answered %d", r.StatusCode)
	}
	return r.Body, nil
}

func read(ctx context.Context, url string, most int64) ([]byte, error) {
	r, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("it is too large")
	}
	return b, err
}

// fetchSystem gets the file of an Igor OS whole before a device is bothered with it. Whoever asked removes it.
func (p *Panel) fetchSystem(ctx context.Context, n leg) (at string, err error) {
	ctx, done := context.WithTimeout(ctx, 15*time.Minute)
	defer done()
	defer func() {
		if err != nil {
			err = fmt.Errorf("Igor OS could not be fetched: %w", err)
		}
	}()
	r, err := get(ctx, n.url)
	if err != nil {
		return "", err
	}
	defer r.Close()
	f, err := os.CreateTemp(p.Dir, partOfAFile)
	if err != nil {
		return "", errors.New("there is no room for it")
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, mostSystem))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && hex.EncodeToString(h.Sum(nil)) != n.sum {
		err = errors.New("it is not the file that was meant")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// startSystems reads the list this app came with, and clears away what an end in the middle left.
func (p *Panel) startSystems() {
	p.systems = map[string]far{}
	if old, err := filepath.Glob(filepath.Join(p.Dir, partOfAFile)); err == nil {
		for _, f := range old {
			os.Remove(f)
		}
	}
	if p.Programs == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(p.Programs, listFile))
	if err != nil {
		return
	}
	if all, err := systemList(b); err != nil {
		slog.Error("The list of Igor OS could not be read", "err", err)
	} else {
		p.systems = all
	}
}

// claim keeps two from sending a device something at once.
func (p *Panel) claim(id, what string) (release func(), err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.going[id] != "" {
		return nil, errors.New("one is on its way already")
	}
	p.going[id] = what
	return func() { p.mu.Lock(); delete(p.going, id); p.mu.Unlock() }, nil
}
