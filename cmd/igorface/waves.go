package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/face"
	drawn "github.com/bruhautomation/igor/internal/waves"
)

// waves draws a set of sounds from its folder.
func waves(dir string, doc []byte, w, h int) ([]byte, error) {
	var s face.Sounds
	if err := json.Unmarshal(doc, &s); err != nil {
		return nil, err
	}
	all := map[string][]byte{}
	for n, file := range s.Sounds {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil, err
		}
		all[n] = b[44:]
	}
	return drawn.Draw(s.Name, all, w, h)
}

// themeWaves does the same for a set that comes with Igor.
func themeWaves(name, theme string, w, h int) ([]byte, error) {
	l, all := audio.Shelf(""), map[string][]byte{}
	for _, when := range face.Moments {
		id := "theme"
		if when == "let" {
			id = "same"
		}
		if b := drawn.Of(l, when, id, theme); len(b) > 0 {
			all[when] = b
		}
	}
	return drawn.Draw(name, all, w, h)
}
