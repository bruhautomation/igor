package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// What the program asks for with a file is done once, and nothing else is.
func TestAsk(t *testing.T) {
	for _, what := range []string{AskErase, AskRestart, AskOff} {
		d := t.TempDir()
		s := &Setup{Dir: d, Times: Usual}
		if err := s.Begin(); err != nil {
			t.Fatal(err)
		}
		if is, ok := Read(d); !ok || !is.Power {
			t.Fatal("it does not say what it can do")
		}
		ask, did := filepath.Join(d, "ask"), make(chan string, 3)
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		over := make(chan bool)
		go func() { s.Watch(ctx, nil, Hold{}, ask, func(w string) { did <- w }); close(over) }()
		_ = os.WriteFile(ask, []byte("make tea\n"), 0o600)
		time.Sleep(500 * time.Millisecond)
		if _, err := os.Stat(ask); err == nil || len(did) > 0 {
			t.Error("nonsense was done, or stays there")
		}
		_ = os.WriteFile(ask, []byte(what+"\n"), 0o600)
		<-over
		if ctx.Err() != nil || len(did) != 1 || <-did != what {
			t.Error("it was not done:", what)
		}
		if _, err := os.Stat(ask); err == nil {
			t.Error("it would be done again after the next start")
		}
		stop()
	}
}

// It leaves when what is new has settled, at once when nothing is, and in the end anyway.
func TestSettle(t *testing.T) {
	s := &Setup{Dir: t.TempDir(), Times: Times{Step: time.Millisecond}}
	if err := s.Begin(); err != nil {
		t.Fatal(err)
	}
	s.Settle(func() bool { return false }, time.Minute)
	if is, _ := Read(s.Dir); is.Waits {
		t.Error("it waits for nothing")
	}
	n := 0
	s.Settle(func() bool { n++; return n < 20 }, time.Minute)
	if is, _ := Read(s.Dir); !is.Waits || n != 20 {
		t.Error("it does not say that it waits", n)
	}
	was := time.Now()
	s.Settle(func() bool { return true }, 50*time.Millisecond)
	if d := time.Since(was); d < 50*time.Millisecond || d > 5*time.Second {
		t.Error("it waited", d)
	}
}
