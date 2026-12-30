package main

import (
	"context"
	"log/slog"
	"time"
)

// words are the wake words of the owner's own, for the page. Home Assistant asks which there are only when it
// connects, so it is made to connect again after a change.
type words struct{ g *igor }

func (w words) Own() map[string]string { return w.g.ears.Own() }

func (w words) Record(ctx context.Context, say string, long time.Duration) ([]int16, error) {
	return w.g.ears.Record(ctx, say, long)
}

func (w words) Learn(id string, config, model []byte) error {
	err := w.g.ears.Learn(id, config, model)
	if err == nil {
		slog.Info("A wake word was taken in", "word", id)
		w.g.house.Again()
	}
	return err
}

func (w words) Forget(id string) error {
	err := w.g.ears.Forget(id)
	if err == nil {
		w.g.house.Again()
	}
	return err
}
