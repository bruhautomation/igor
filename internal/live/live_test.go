//go:build linux

package live

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A decoder that is not one: it fills pictures with a letter, and ends after four.
func TestPlayer(t *testing.T) {
	d := filepath.Join(t.TempDir(), "decoder")
	if err := os.WriteFile(d, []byte("#!/bin/sh\nfor i in 1 2 3 4; do head -c 4356 /dev/zero | tr '\\0' A >&3; sleep 0.05; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := make(chan Picture, 64)
	asked := make(chan string, 64)
	p := &Player{Decoder: d, Show: func(m Picture) { got <- m }, Stream: func(_ context.Context, c string) (string, error) {
		asked <- c
		if c == "camera.none" {
			return "", errors.New("it has no stream")
		}
		return "http://192.0.2.1/x", nil
	}}
	p.Setup()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go p.Run(ctx)
	p.Want("camera.none", 32, 32)
	if c := <-asked; c != "camera.none" {
		t.Fatal(c)
	}
	p.Want("camera.door", 33, 33)
	for i := range 4 {
		select {
		case m := <-got:
			if m.Camera != "camera.door" || m.Image.Rect.Dx() != 33 || m.Image.Pix[100] != 'A' {
				t.Fatalf("picture %d: %s %v %d", i, m.Camera, m.Image.Rect, m.Image.Pix[100])
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no picture", i)
		}
	}
	<-asked
	p.Want("", 0, 0)
	time.Sleep(150 * time.Millisecond)
	for len(got) > 0 {
		<-got
	}
	select {
	case <-got:
		t.Error("it goes on after it was told to stop")
	case c := <-asked:
		t.Error("asked again for", c)
	case <-time.After(300 * time.Millisecond):
	}
}

// The end of one camera's video is nothing against the camera that is wanted by then.
func TestSwitchWhileOneEnds(t *testing.T) {
	d := filepath.Join(t.TempDir(), "decoder")
	if err := os.WriteFile(d, []byte("#!/bin/sh\nhead -c 1024 /dev/zero >&3; sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	lost := 0
	for range 150 {
		asked, got := make(chan bool, 1), make(chan bool, 8)
		p := &Player{Decoder: d, Show: func(Picture) { got <- true }, Stream: func(_ context.Context, c string) (string, error) {
			if c == "camera.none" {
				asked <- true
				return "", errors.New("it has no stream")
			}
			return "http://192.0.2.1/x", nil
		}}
		p.Setup()
		ctx, stop := context.WithCancel(context.Background())
		go p.Run(ctx)
		p.Want("camera.none", 16, 16)
		<-asked
		p.Want("camera.door", 16, 16)
		select {
		case <-got:
		case <-time.After(3 * time.Second):
			lost++
		}
		stop()
		if lost > 2 {
			break
		}
	}
	if lost > 0 {
		t.Error("the other camera did not come up, times:", lost)
	}
}
