// Command igorface looks at faces, themes, sounds and panels without a device: igorface gallery/*/* says what is
// wrong with them, and igorface -o picture.png gallery/faces/<one> draws one the way a device does. See gallery/.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/pages"
	"github.com/bruhautomation/igor/internal/photos"
	"github.com/bruhautomation/igor/internal/ui"
)

// What an item is, by the file in its folder.
var files = map[string]string{"face.json": "face", "theme.json": "theme", "sounds.json": "sounds", "panel.yaml": "panel"}

var parts *bool

func main() {
	out := flag.String("o", "", "draw it into this file")
	show := flag.String("show", "", "of a face or theme: home, saver, night, weather or calendar")
	at := flag.String("at", "10:08", "the time on it")
	size := flag.String("size", "1280x800", "the screen's width and height")
	page := flag.Int("page", 1, "of a panel: which page")
	parts = flag.Bool("parts", false, "of what comes with Igor: draw the one made of parts, which a copy begins with")
	flag.Parse()
	if flag.NArg() == 0 || *out != "" && flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "igorface <folder>...   or   igorface -o picture.png <folder>")
		os.Exit(2)
	}
	var w, h int
	if _, err := fmt.Sscanf(*size, "%dx%d", &w, &h); err != nil {
		fmt.Fprintln(os.Stderr, "the size is written like 1280x800")
		os.Exit(2)
	}
	bad := false
	for _, dir := range flag.Args() {
		err := check(dir)
		if *out != "" && err == nil {
			var b []byte
			if b, err = draw(dir, *show, *at, *page, w, h); err == nil {
				err = os.WriteFile(*out, b, 0o644)
			}
		}
		if err != nil {
			fmt.Printf("%s: %v\n", dir, err)
			bad = true
			continue
		}
		fmt.Printf("%s is fine\n", dir)
	}
	if bad {
		os.Exit(1)
	}
}

// shelves are the kinds by the folder something lies in, for what comes with Igor and has no file of its own.
var shelves = map[string]string{"faces": "face", "themes": "theme", "sounds": "sounds", "panels": "panel"}

// builtin is what comes with Igor, when this is one of these.
func builtin(dir string) (kind string, b *face.Builtin, err error) {
	doc, err := os.ReadFile(filepath.Join(dir, "builtin.json"))
	if err != nil {
		return "", nil, nil
	}
	at, _ := filepath.Abs(dir)
	b, err = face.ReadBuiltin(doc)
	return shelves[filepath.Base(filepath.Dir(at))], b, err
}

func kind(dir string) (string, []byte, error) {
	for name, k := range files {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return k, b, nil
		}
	}
	return "", nil, errors.New("there is no face.json, theme.json, sounds.json or panel.yaml in it")
}

// pack is a face or a theme the way a device gets it: only the files that it names.
func pack(dir, kind string, doc []byte) (face.Pack, error) {
	p := face.Pack{Kind: kind, ID: "own-" + filepath.Base(filepath.Clean(dir)), Doc: doc, Files: map[string][]byte{}}
	if kind == "theme" {
		return p, nil
	}
	for _, name := range face.Named(doc) {
		if name != filepath.Base(name) {
			return p, fmt.Errorf("%q has to lie beside face.json", name)
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return p, fmt.Errorf("the file %q is not there", name)
		}
		p.Files[name] = b
	}
	return p, nil
}

// check says what is wrong. Every face is drawn lying down and standing up.
func check(dir string) error {
	_, in, bad := builtin(dir)
	if bad != nil {
		return bad
	}
	k, doc, err := kind(dir)
	if err != nil && in != nil {
		return nil
	}
	if err != nil {
		return err
	}
	switch k {
	case "face", "theme":
		p, err := pack(dir, k, doc)
		if err != nil {
			return err
		}
		if k == "theme" {
			if t, err := face.ReadTheme(doc); err != nil || len(t.Colors) == 0 {
				return err // only settings: there is nothing to draw
			}
		}
		for _, z := range [][2]int{{960, 600}, {600, 960}, {960, 480}} {
			if _, err := ui.Portrait(p, "", "22:58", z[0], z[1]); err != nil {
				return err
			}
		}
		return nil
	case "panel":
		_, err := pages.Portrait(string(doc), 1, 640, 400, time.Now(), nil)
		return err
	}
	return face.ReadSounds(doc, func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, filepath.Base(name))) })
}

func draw(dir, show, at string, page, w, h int) ([]byte, error) {
	if k, in, err := builtin(dir); err != nil {
		return nil, err
	} else if in != nil && !*parts {
		return shipped(k, in, show, at, w, h)
	}
	k, doc, err := kind(dir)
	if err != nil {
		return nil, err
	}
	switch k {
	case "sounds":
		return waves(dir, doc, w, h)
	case "panel":
		t, err := time.Parse("15:04", at)
		if err != nil {
			return nil, errors.New("the time is written like 10:08")
		}
		n := time.Now()
		return pages.Portrait(string(doc), page, w, h, time.Date(n.Year(), n.Month(), n.Day(), t.Hour(), t.Minute(), 0, 0, time.Local), icons)
	}
	p, err := pack(dir, k, doc)
	if err != nil {
		return nil, err
	}
	m, err := ui.Portrait(p, show, at, w, h)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, m)
	return b.Bytes(), err
}

// shipped draws what comes with Igor the way a device does that has chosen it.
func shipped(kind string, in *face.Builtin, show, at string, w, h int) ([]byte, error) {
	if kind == "sounds" {
		v, _ := in.Set["sound.theme"].(string)
		return themeWaves(in.Name, v, w, h)
	}
	set := map[string]any{"saver.bright": 100., "calendar.of": "calendar.home"}
	maps.Copy(set, in.Set)
	if show == "" {
		if show = "home"; slices.Contains(in.Use, "screensaver") {
			show = "saver"
		}
	}
	n := 0
	m, err := ui.Shown(set, show, at, w, h, func(w, h int) *ui.Photo {
		n++
		p, err := photos.Decode(photos.Painted(2*(n-1)), 1920)
		if err != nil {
			return nil
		}
		return &ui.Photo{Image: photos.Filling(p, w, h)}
	})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, m)
	return b.Bytes(), err
}

var path = regexp.MustCompile(` d="([^"]+)"`)

// icons gets Material Design icons from where they are published, for there is no Home Assistant to ask.
func icons(ctx context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		q, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://cdn.jsdelivr.net/npm/@mdi/svg@7.4.47/svg/"+strings.TrimPrefix(n, "mdi:")+".svg", nil)
		if err != nil {
			return out, err
		}
		resp, err := http.DefaultClient.Do(q)
		if err != nil {
			return out, err
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		out[n] = ""
		if m := path.FindSubmatch(b); m != nil && resp.StatusCode == http.StatusOK {
			out[n] = string(m[1])
		} else {
			fmt.Fprintf(os.Stderr, "there is no icon %s\n", n)
		}
	}
	return out, nil
}
