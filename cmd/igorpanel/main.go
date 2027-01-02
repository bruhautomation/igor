// Command igorpanel is Igor's page in Home Assistant's side bar.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	_ "golang.org/x/crypto/x509roots/fallback" // this runs without a system around it, which would have them

	"github.com/bruhautomation/igor/internal/pages"
	"github.com/bruhautomation/igor/internal/panel"
)

// Version is the app's, and so that of the programs it brings the devices.
var Version = "0.0.0"

func main() {
	port := flag.String("web", ":8099", "the address it answers at")
	dir := flag.String("data", "/data", "where it keeps its file")
	programs := flag.String("programs", "/programs", "the folder of the programs for the devices")
	news := flag.String("news", "/CHANGELOG.md", "the file that says what is new")
	pretend := flag.String("devices", "", "for work on the panel, without Home Assistant: name=address=code,...")
	house := flag.String("house", "", "for work on the panels, without Home Assistant: a file with a made-up house")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	h := panel.House{URL: "ws://supervisor/core/websocket", REST: "http://supervisor/core/api", Core: "http://homeassistant:8123", Token: os.Getenv("SUPERVISOR_TOKEN"), Near: &panel.Knocks{}}
	p := &panel.Panel{Dir: *dir, Find: h.Find, New: h.New, Add: h.Add, Key: h.Key, Held: h.Held, Hold: h.Hold, Rename: h.Rename, Sun: h.Sun, Photos: h.Photos, Choose: h.Choose, Lists: h.Lists, Agenda: h.Agenda, Version: Version, Programs: *programs, News: *news,
		Gallery: "https://raw.githubusercontent.com/bruhautomation/igor/main/gallery",
		Systems: "https://raw.githubusercontent.com/bruhautomation/igor/main/homeassistant/systems.txt",
		From:    "172.30.32.2"} // the address Home Assistant's pages come from
	l := &pages.Live{URL: h.URL, REST: h.REST, Token: h.Token}
	if *pretend != "" {
		p.From, p.Gallery, p.Systems, p.Add, p.Key, p.Photos, p.Sun = "127.0.0.1", "", "", nil, nil, nil, nil
		if *house != "" {
			var err error
			if l, err = pages.Pretend(*house); err != nil {
				slog.Error("The pretend house could not be read", "err", err)
			}
		}
		names, chosen := map[string][2]string{}, map[string]string{}
		p.Agenda = nil
		p.Choose = func(_ context.Context, entity, option string) error { chosen[entity] = option; return nil }
		p.Lists = func(context.Context) (panel.Lists, error) {
			return panel.Lists{"calendar.of": {{Value: "calendar.family", Name: "Family", Color: "#5b8def"}, {Value: "calendar.school", Name: "School", Color: "#f2b84b"}, {Value: "calendar.work", Name: "Work", Color: "#4fc4ae"}},
				"weather.of":  {{Value: "weather.forecast_home", Name: "Home"}, {Value: "weather.cabin", Name: "The cabin"}},
				"photos.from": {{Value: "photos", Name: "photos"}, {Value: "photos/summer", Name: "photos / summer"}}}, nil
		}
		p.Rename = func(_ context.Context, id, name, room string) (string, error) {
			room = strings.TrimPrefix(room, "+")
			names[id] = [2]string{name, room}
			return room, nil
		}
		held := map[string]panel.Held{}
		p.Held = func(_ context.Context, id string) (panel.Held, error) {
			o, ok := held[id]
			if !ok {
				o = panel.Held{Low: 40, High: 80}
			}
			o.Battery, o.Plugs, o.Words = "sensor.a_battery", []panel.Plug{{ID: "switch.charger", Name: "Charger"}, {ID: "switch.lamp", Name: "Lamp"}}, "alias: Battery"
			return o, nil
		}
		p.Hold = func(_ context.Context, id, plug string, low, high int) error {
			held[id] = panel.Held{Plug: plug, Low: low, High: high}
			return nil
		}
		p.New = func(context.Context) ([]panel.New, []panel.Room, error) {
			return []panel.New{{ID: "02aa00000001", Name: "Echo", Model: "Echo Dot 2nd generation"}}, []panel.Room{{ID: "den", Name: "Den"}, {ID: "hall", Name: "Hall"}}, nil
		}
		p.Find = func(context.Context) (out []panel.Found, err error) {
			for _, d := range strings.Split(*pretend, ",") {
				if v := strings.Split(d, "="); len(v) == 3 {
					f := panel.Found{ID: v[0], Name: v[0], Address: v[1], Code: v[2], Picks: map[string]panel.Pick{}}
					for k, was := range map[string]string{"house.agent": "Igor", "house.agent2": "Butler", "house.pause": "default"} {
						o := []string{"preferred", "Igor", "Butler", "Story teller"}
						if k == "house.pause" {
							o = []string{"default", "relaxed", "aggressive"}
						}
						f.Picks[k] = panel.Pick{Entity: v[0] + "/" + k, Value: cmp.Or(chosen[v[0]+"/"+k], was), Options: o}
					}
					if n, ok := names[v[0]]; ok {
						f.Name, f.Room, f.Area = n[0], n[1], n[1]
					}
					out = append(out, f)
				}
			}
			return out, nil
		}
	}
	var err error
	if p.Pages, err = pages.Open(*dir, l); err != nil {
		slog.Error("The panels could not be read; there are none for now", "err", err)
	} else {
		if *house == "" {
			go l.Run(context.Background())
		}
		go func() {
			door := http.NewServeMux()
			door.Handle("/", p.Pages.Handler())
			door.Handle("/train/", p.Trainer())
			if *pretend == "" {
				door.Handle("/line/", p.Line(h))
				door.Handle("/here", p.Here(h.Near, h.Return))
			} else {
				door.Handle("/here", p.Here(h.Near, func(_ context.Context, n panel.New, proved bool) (bool, error) {
					slog.Info("A device said where it is", "name", n.Name, "at", n.Address, "proved", proved)
					return false, nil
				}))
			}
			s := &http.Server{Addr: fmt.Sprint(":", panel.PagesPort), Handler: door, ReadHeaderTimeout: 10 * time.Second}
			slog.Error("The panels ended", "err", s.ListenAndServe())
		}()
	}
	if err := p.Setup(); err != nil {
		slog.Error("What was kept could not be read; starting afresh", "err", err)
	}
	go p.Run(context.Background())
	go func() {
		if *pretend == "" {
			if err := p.Offer(context.Background(), "http://supervisor", h.Token); err != nil {
				slog.Warn("Other apps cannot be told the key to this one", "err", err)
			}
		}
		s := &http.Server{Addr: fmt.Sprint(":", panel.BrainPort), Handler: p.Brain(), ReadHeaderTimeout: 10 * time.Second}
		slog.Error("The door for other apps closed", "err", s.ListenAndServe())
	}()
	slog.Info("The panel is up", "at", *port, "version", Version)
	s := &http.Server{Addr: *port, Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	slog.Error("The panel ended", "err", s.ListenAndServe())
	os.Exit(1)
}
