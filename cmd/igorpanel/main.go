// Command igorpanel is OpenIgor's page in Home Assistant's side bar.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/panel"
)

func main() {
	port := flag.String("web", ":8099", "the address it answers at")
	dir := flag.String("data", "/data", "where it keeps its file")
	pretend := flag.String("devices", "", "for work on the panel, without Home Assistant: name=address=code,...")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	h := panel.House{URL: "ws://supervisor/core/websocket", REST: "http://supervisor/core/api", Token: os.Getenv("SUPERVISOR_TOKEN")}
	p := &panel.Panel{Dir: *dir, Find: h.Find, New: h.New, Add: h.Add, From: "172.30.32.2"} // the address Home Assistant's pages come from
	if *pretend != "" {
		p.From, p.Add = "127.0.0.1", nil
		p.New = func(context.Context) ([]panel.New, []panel.Room, error) {
			return []panel.New{{ID: "02aa00000001", Name: "Echo", Model: "Echo Dot 2nd generation"}}, []panel.Room{{ID: "den", Name: "Den"}, {ID: "hall", Name: "Hall"}}, nil
		}
		p.Find = func(context.Context) (out []panel.Found, err error) {
			for _, d := range strings.Split(*pretend, ",") {
				if v := strings.Split(d, "="); len(v) == 3 {
					out = append(out, panel.Found{ID: v[0], Name: v[0], Address: v[1], Code: v[2]})
				}
			}
			return out, nil
		}
	}
	if err := p.Setup(); err != nil {
		slog.Error("What was kept could not be read; starting afresh", "err", err)
	}
	slog.Info("The panel is up", "at", *port)
	s := &http.Server{Addr: *port, Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	slog.Error("The panel ended", "err", s.ListenAndServe())
	os.Exit(1)
}
