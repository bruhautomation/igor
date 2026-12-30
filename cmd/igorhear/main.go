// Command igorhear is an exam for a wake word: it plays recordings to the very code that listens on a
// device, and counts what was heard. WAV files, 16 bits or floating point, 16000 a second, one channel.
//
//	igorhear -word okay_nabu clips/of/the/word          how many it hears
//	igorhear -word okay_nabu -false hours/of/talking     how often it is wrong in an hour
//	igorhear ... -noise some/music -snr 5                the same with something playing
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/voice"
)

func main() {
	models := flag.String("models", "base/models", "where the wake words are")
	word := flag.String("word", "", "which one")
	sense := flag.String("sense", "normal", "low, normal or high")
	wrong := flag.Bool("false", false, "the recordings do not hold the word: count false alarms")
	noise := flag.String("noise", "", "recordings to play at the same time")
	snr := flag.Float64("snr", 10, "how much louder the word is than the noise, in decibels")
	list := flag.Bool("list", false, "name the files that were missed, or wrongly heard")
	most := flag.Int("most", 0, "take only this many files")
	flag.Parse()
	var w *voice.Word
	for _, k := range voice.Words(*models) {
		if k.ID == *word {
			w = &k
		}
	}
	if w == nil || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "say which word there is a model for, and a folder of recordings")
		os.Exit(2)
	}
	behind := find([]string{*noise}, 0)
	for _, dir := range flag.Args() {
		files := find([]string{dir}, *most)
		type result struct {
			name  string
			times int
			secs  float64
		}
		all := make([]result, len(files))
		var wait sync.WaitGroup
		next := make(chan int)
		for range runtime.NumCPU() {
			wait.Go(func() {
				for i := range next {
					r := rand.New(rand.NewPCG(1, uint64(i)))
					s := read(files[i])
					if len(s) == 0 {
						continue
					}
					if len(behind) > 0 {
						mix(s, read(behind[r.IntN(len(behind))]), *snr, r)
					}
					all[i] = result{files[i], w.Heard(*sense, room(s, r)), float64(len(s)) / hw.MicRate}
				}
			})
		}
		for i := range files {
			next <- i
		}
		close(next)
		wait.Wait()
		n, heard, times, secs := 0, 0, 0, 0.
		for _, a := range all {
			if a.name == "" {
				continue
			}
			if a.times < 0 {
				os.Exit(1) // said in the log; a silent model must not pass for a careful one
			}
			n, times, secs = n+1, times+a.times, secs+a.secs
			if a.times > 0 {
				heard++
			}
			if *list && (a.times > 0) == *wrong {
				fmt.Println("   ", a.name)
			}
		}
		if n == 0 {
			fmt.Println(dir, "holds no recordings of the right kind")
			continue
		}
		if *wrong {
			fmt.Printf("%s, %s: %d false alarms in %.1f hours, %d recordings\n", *word, dir, times, secs/3600, n)
		} else {
			fmt.Printf("%s, %s: heard %d of %d, %.1f %%\n", *word, dir, heard, n, 100*float64(heard)/float64(n))
		}
	}
}

func find(dirs []string, most int) (out []string) {
	for _, d := range dirs {
		if d == "" {
			continue
		}
		_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".wav") {
				out = append(out, p)
			}
			return nil
		})
	}
	sort.Strings(out)
	if most > 0 && len(out) > most {
		r := rand.New(rand.NewPCG(7, 7))
		r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		out = out[:most]
	}
	return out
}

func read(p string) []int16 {
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 44 || string(b[:4]) != "RIFF" {
		return nil
	}
	kind, bits, good := uint16(0), uint16(0), false
	for b = b[12:]; len(b) >= 8; {
		name, n := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:]))
		b = b[8:]
		n = min(max(n, 0), len(b))
		if name == "fmt " && n >= 16 {
			kind, bits = binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[14:])
			good = binary.LittleEndian.Uint16(b[2:]) == 1 && binary.LittleEndian.Uint32(b[4:]) == hw.MicRate
		}
		if name == "data" && good {
			b = b[:n]
			switch {
			case kind == 1 && bits == 16:
				s := make([]int16, n/2)
				for i := range s {
					s[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
				}
				return s
			case kind == 3 && bits == 32:
				s := make([]int16, n/4)
				for i := range s {
					s[i] = int16(32767 * max(min(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])), 1), -1))
				}
				return s
			}
			return nil
		}
		b = b[min(n+n%2, len(b)):]
	}
	return nil
}

func power(s []int16) (p float64) {
	for _, v := range s {
		p += float64(v) * float64(v)
	}
	return p / float64(max(len(s), 1))
}

func mix(s, n []int16, snr float64, r *rand.Rand) {
	if len(n) == 0 {
		return
	}
	at := r.IntN(len(n))
	k := math.Sqrt(power(s) / max(power(n), 1) / math.Pow(10, snr/10))
	for i := range s {
		s[i] = int16(max(min(float64(s[i])+k*float64(n[(at+i)%len(n)]), math.MaxInt16), math.MinInt16))
	}
}

// room puts a quiet room around a recording: it never begins the moment a device starts to listen.
func room(s []int16, r *rand.Rand) []int16 {
	out := make([]int16, 2*hw.MicRate+len(s)+hw.MicRate)
	for i := range out {
		out[i] = int16(r.NormFloat64() * 12)
	}
	for i, v := range s {
		k := &out[2*hw.MicRate+i]
		*k = int16(max(min(int(*k)+int(v), math.MaxInt16), math.MinInt16))
	}
	return out
}
