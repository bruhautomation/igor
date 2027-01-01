package main

import (
	"errors"
	"image"
	"log/slog"
	"path/filepath"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/ui"
	"github.com/bruhautomation/igor/internal/web"
)

// Faces and themes of the owner's own, for the page: see internal/face.
type owned struct {
	*face.Shelf
	g *igor
}

// gallery opens what was brought along, and offers it where the settings let one choose.
func (g *igor) gallery(state string) {
	g.faces = face.Open(filepath.Join(state, "faces"))
	g.set.OfferOwn(g.faces.Offers)
}

func (o owned) Put(p face.Pack) error {
	err := o.Shelf.Put(p)
	if err == nil {
		slog.Info("A face or theme was taken in", "id", p.ID)
		o.g.set.OfferOwn(o.Offers)
	}
	return err
}

func (o owned) Drop(id string) error {
	err := o.Shelf.Drop(id)
	o.g.set.OfferOwn(o.Offers)
	return err
}

func (o owned) Draw(q web.Picture) (*image.RGBA, error) {
	if q.W == 0 && q.H == 0 {
		q.W, q.H = o.g.shell.Glass()
	}
	if len(q.Doc) == 0 {
		p, ok := o.Pack(q.ID)
		if !ok {
			return nil, errors.New("there is none with that id here")
		}
		q.Pack = p
	}
	return ui.Portrait(q.Pack, q.Show, q.At, q.W, q.H)
}
