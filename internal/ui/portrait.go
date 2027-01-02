package ui

import (
	"errors"
	"image"
	"slices"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/settings"
)

// Portrait draws how a face or a theme looks on a screen of w by h, with a made-up home. At is the time on it, such
// as 10:08; without one it is now.
func Portrait(p face.Pack, show, at string, w, h int) (*image.RGBA, error) {
	shelf := face.Open("")
	if err := shelf.Put(p); err != nil {
		return nil, err
	}
	use := shelf.All()[p.ID].Use
	if show == "" {
		if show = "home"; p.Kind == "face" && !slices.Contains(use, "home") {
			show = "saver"
		}
	}
	if !slices.Contains([]string{"home", "saver", "night", "weather", "calendar"}, show) {
		return nil, errors.New("show is one of home, saver, night, weather, calendar")
	}
	if w < 300 || h < 300 || w > 1920 || h > 1920 {
		return nil, errors.New("a picture is 300 to 1920 wide and high")
	}
	is := map[string]any{"saver.info": "none"}
	if p.Kind == "theme" {
		is["look.theme"] = p.ID
	} else {
		if show == "saver" && !slices.Contains(use, "screensaver") || show == "home" && !slices.Contains(use, "home") {
			return nil, errors.New(`its "use" does not name that`)
		}
		if is["home.style"], is["saver.kind"] = p.ID, p.ID; show == "night" && !slices.Contains(use, "home") {
			show, is["night.saver"] = "nightsaver", p.ID
		}
	}
	now, err := timed(at)
	if err != nil {
		return nil, err
	}
	m := NewPreviewOf(shelf, settings.Memory(is), show, w, h, now, nil, nil, func(int, int) *Photo { return nil }).Frame(now)
	if p.Kind == "face" && shelf.Spoiled(p.ID) {
		return nil, errors.New("it could not be drawn: one of its parts fails")
	}
	return m, nil
}

func timed(at string) (time.Time, error) {
	now := time.Now()
	if at == "" {
		return now, nil
	}
	t, err := time.Parse("15:04", at)
	if err != nil {
		return now, errors.New("the time is written like 10:08")
	}
	return time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 24, 0, time.Local), nil
}

// Shown draws what comes with Igor the same way, by the settings that choose it. Photo is where the screensaver has its
// pictures from.
func Shown(set map[string]any, show, at string, w, h int, photo func(w, h int) *Photo) (*image.RGBA, error) {
	now, err := timed(at)
	if err != nil {
		return nil, err
	}
	p := NewPreview(settings.Memory(set), show, w, h, now, nil, nil, photo)
	m := p.Frame(now)
	for i := range 20 { // what fades in is there then
		m = p.Frame(now.Add(time.Duration(i+1) * 500 * time.Millisecond))
	}
	return m, nil
}
