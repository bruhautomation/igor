package helper

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

func TestCamera(t *testing.T) {
	a := &app{has: `,"camera","behind"`}
	d := open(t, a)
	defer d.Host.Close()
	if d.Camera == nil || d.Behind == nil || d.Video != nil {
		t.Fatal("not what the app has")
	}
	if d.Camera.On() {
		t.Error("it is on before anybody looks")
	}
	for i := byte(1); i < 3; i++ {
		m, err := d.Camera.Picture(t.Context())
		if err != nil || m.Rect.Dx() != 2 || m.Rect.Dy() != 3 || m.Pix[0] != i || m.Pix[23] != i {
			t.Fatal(i, m, err)
		}
	}
	if q := soon(t, a.asks, "question"); !strings.Contains(q, `"front"`) {
		t.Error(q)
	}
	if !d.Camera.On() {
		t.Error("it went off at once")
	}
	if _, err := d.Camera.Picture(t.Context()); err == nil || err.Error() != "no!" {
		t.Error("the reason is lost:", err)
	}
	if soon(t, a.asks, "end") != "off" || d.Camera.On() {
		t.Error("it stays on after it failed")
	}
	if _, err := d.Behind.Picture(t.Context()); err != nil {
		t.Fatal(err)
	}
	if q := soon(t, a.asks, "question"); !strings.Contains(q, `"back"`) {
		t.Error(q)
	}
	d.Behind.Stop()
	if soon(t, a.asks, "end") != "off" || d.Behind.On() {
		t.Error("it does not stop")
	}
	for k, want := range map[hw.Camera]hw.Turn{d.Camera: 90, d.Behind: 270} {
		if got := k.(hw.Upright).Upright(90); got != want {
			t.Errorf("turned by %d, not %d", got, want)
		}
	}
	// With only the one on the back, that is the one there is.
	if d := open(t, &app{has: `,"behind"`}); d.Camera == nil || d.Behind != nil {
		t.Error("the one on the back is not found")
	}
}

func TestVideo(t *testing.T) {
	a := &app{has: `,"video"`}
	d := open(t, a)
	defer d.Host.Close()
	in, err := d.Video(context.Background(), "http://192.0.2.1/x.m3u8", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if q := soon(t, a.asks, "question"); !strings.Contains(q, `"url":"http://192.0.2.1/x.m3u8"`) || !strings.Contains(q, `"w":4`) {
		t.Error(q)
	}
	_ = in.SetReadDeadline(time.Now().Add(5 * time.Second))
	for i := byte(1); i < 4; i++ {
		b := make([]byte, 32)
		if _, err := io.ReadFull(in, b); err != nil || b[0] != i || b[31] != i {
			t.Fatal(i, b, err)
		}
	}
}
