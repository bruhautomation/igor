package voice

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	mww "github.com/bruhautomation/openigor/internal/third_party/microwakeword"
)

// Word is a wake word there is a model for.
type Word struct {
	ID, Phrase string
	path       string
	cutoff     float64
	window     int
	step       int
}

// Words finds the models in some folders: a .tflite and beside it the .json that says how to use it.
// Of two with one name the later folder's counts, so an owner's own goes before what came with the device.
func Words(dirs ...string) (out []Word) {
	by := map[string]Word{}
	for _, d := range dirs {
		all, _ := filepath.Glob(filepath.Join(d, "*.json"))
		for _, p := range all {
			var j struct {
				Wake  string `json:"wake_word"`
				Micro struct {
					Cutoff float64 `json:"probability_cutoff"`
					Window int     `json:"sliding_window_size"`
					Step   int     `json:"feature_step_size"`
				} `json:"micro"`
				Cutoff float64 `json:"probability_cutoff"`
				Window int     `json:"sliding_window_size"`
				Step   int     `json:"feature_step_size"`
			}
			b, err := os.ReadFile(p)
			if err != nil || json.Unmarshal(b, &j) != nil {
				continue
			}
			id := strings.TrimSuffix(filepath.Base(p), ".json")
			w := Word{ID: id, Phrase: j.Wake, path: strings.TrimSuffix(p, ".json") + ".tflite", cutoff: max(j.Micro.Cutoff, j.Cutoff), window: max(j.Micro.Window, j.Window), step: max(j.Micro.Step, j.Step)}
			if _, err := os.Stat(w.path); err != nil {
				continue
			}
			if w.Phrase == "" {
				w.Phrase = strings.ReplaceAll(id, "_", " ")
			}
			if w.cutoff == 0 {
				w.cutoff = .95
			}
			if w.window == 0 {
				w.window = 5
			}
			if w.step == 0 {
				w.step = 10
			}
			by[id] = w
		}
	}
	for _, w := range by {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Phrase < out[j].Phrase })
	return out
}

// ear listens for one word.
type ear struct {
	Word
	d    *mww.Detector
	most float64
}

// hearing is how much a sensitivity moves the threshold towards certain or towards even odds.
var hearing = map[string]float64{"low": .5, "normal": 1, "high": 2.2}

func newEar(w Word, sense string) (r *ear) {
	defer func() { // a file that is not a model can lead the reader of it astray
		if e := recover(); e != nil {
			slog.Error("A wake word could not be used", "word", w.ID, "err", e)
			r = nil
		}
	}()
	k := hearing[sense]
	if k == 0 {
		k = 1
	}
	c := max(1-(1-w.cutoff)*k, .5)
	d, err := mww.NewDetector(mww.Config{ModelPath: w.path, ProbabilityCutoff: c, SlidingWindowSize: w.window, FeaturesStepMs: w.step})
	if err != nil {
		slog.Error("A wake word could not be used", "word", w.ID, "err", err)
		return nil
	}
	return &ear{Word: w, d: d}
}

func (e *ear) hear(b []int16) bool {
	yes := e.d.ProcessAudio(b)
	e.most = max(e.most*.98, e.d.SlidingAverage())
	if yes {
		e.d.Reset()
	}
	return yes
}

// Heard says how often a word is heard in a recording, by the same code that listens on a device, or -1
// when its model cannot be used.
func (w Word) Heard(sense string, s []int16) (n int) {
	e := newEar(w, sense)
	if e == nil {
		return -1
	}
	for ; len(s) >= 320; s = s[320:] {
		if e.hear(s[:320]) {
			n++
		}
	}
	return n
}
