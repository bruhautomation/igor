package pages

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/surface"
)

// Picture draws a page of a layout, the first of which is 1, as it would look on a glass of w by h now.
// Standing up, that is the page's " tall" one where it has one. It only looks: nothing is done by it.
func (b *Book) Picture(doc json.RawMessage, page, w, h int) ([]byte, error) {
	d, err := fromJSON(doc)
	if err != nil {
		return nil, err
	}
	b.drawn <- struct{}{}
	defer func() { <-b.drawn }()
	w, h = min(max(w, 200), 1920), min(max(h, 200), 1920)
	ctx, done := context.WithTimeout(context.Background(), 12*time.Second)
	defer done()
	up, _, loc, half, dark := b.l.glance()
	v, now := b.l.view(), b.now().In(loc)
	theme, part := partOf(now, dark)
	with := asks{when: theme, part: part, icons: b.paths(), kept: true}
	m, err := build(&v, d, with)
	if err == nil && len(m.wants) > 0 {
		b.getIcons(ctx, m.wants)
		with.icons = b.paths()
		m, err = build(&v, d, with)
	}
	if err != nil {
		return nil, err
	}
	if page < 1 || page > len(m.pages) {
		return nil, fmt.Errorf("There is no page %d. There are %d.", page, len(m.pages))
	}
	if name, tall := strings.CutSuffix(m.pages[page-1], " tall"); tall && h > w {
		for i, n := range m.pages {
			if n == name {
				page = i + 1
			}
		}
	}
	var room surface.Room
	if err := json.Unmarshal(m.room, &room); err != nil {
		return nil, err
	}
	s := surface.New(w, h)
	s.SetClock(clock(now, half))
	s.SetDay(ampm(now, half), today(now, half))
	if !up {
		s.SetTrouble("No connection to Home Assistant")
	}
	s.SetRoom(room)
	s.Page(page - 1)
	for id, st := range m.states(v.things) {
		s.SetState(id, st)
	}
	if up && len(m.charts) > 0 {
		b.charts.refresh(context.Background(), m.charts)
		for _, of := range m.charts {
			for b.charts.of(of) == nil && ctx.Err() == nil {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	for key, of := range m.charts {
		if c := b.charts.of(of); c != nil {
			s.SetChart(key, *c)
		}
	}
	for s.Building() {
		if s.Step(); ctx.Err() != nil {
			return nil, errors.New("The picture took too long to draw.")
		}
		time.Sleep(2 * time.Millisecond)
	}
	s.Step()
	if up {
		b.look(ctx, s)
	}
	for range 100 { // what glides gets there
		if _, more := s.Step(); !more {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	var out bytes.Buffer
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, s.Canvas)
	return out.Bytes(), err
}

// look gives a drawing the pictures it wants.
func (b *Book) look(ctx context.Context, s *surface.Surface) {
	ctx, done := context.WithTimeout(ctx, 4*time.Second)
	defer done()
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := map[string]*image.RGBA{}
	for name, z := range s.Watching() {
		wg.Go(func() {
			raw, err := b.l.picture(ctx, strings.TrimSuffix(name, "+"), max(z[0], 1), max(z[1], 1), 74)
			if err != nil {
				return
			}
			if m, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
				on := image.NewRGBA(image.Rect(0, 0, m.Bounds().Dx(), m.Bounds().Dy()))
				draw.Draw(on, on.Rect, m, m.Bounds().Min, draw.Src)
				mu.Lock()
				got[name] = on
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for name, m := range got {
		id, large := strings.CutSuffix(name, "+")
		s.SetFrame(id, large, m)
	}
}
