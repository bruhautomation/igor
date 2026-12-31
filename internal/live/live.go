// Package live shows a camera's video as it happens. Home Assistant gives the stream, and a separate
// ffmpeg decodes it, held to a share of the memory. Where there is no ffmpeg, or a camera has no
// stream, there are still the pictures that come one by one.
package live

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const perSecond = 12

// Picture is one of a camera's. It is drawn over two pictures later.
type Picture struct {
	Camera string
	Image  *image.RGBA
}

// Player shows one camera at a time.
type Player struct {
	Decoder string // ffmpeg's path
	Stream  func(ctx context.Context, camera string) (url string, err error)
	Show    func(Picture)
	want    chan ask
}

type ask struct {
	camera string
	w, h   int
}

type over struct {
	run    context.Context
	played bool
}

// Setup makes it ready to run.
func (p *Player) Setup() { p.want = make(chan ask, 1) }

// Want says which camera to show and how large; "" is none.
func (p *Player) Want(camera string, w, h int) {
	a := ask{camera, w, h} // to the pixel: drawing it at another size costs ten times as much
	for {
		select {
		case p.want <- a:
			return
		default:
		}
		select {
		case <-p.want: // nobody saw that one yet
		default:
		}
	}
}

// Run plays until ctx is done.
func (p *Player) Run(ctx context.Context) {
	refuse := map[string]time.Time{}
	var is ask
	var now context.Context // of what plays; another one's end means nothing any more
	stop, ended := func() {}, make(chan over)
	defer func() { stop() }()
	var again <-chan time.Time
	begin := func() {
		stop()
		stop, again = func() {}, nil
		if is.camera == "" {
			return
		}
		if left := time.Until(refuse[is.camera]); left > 0 {
			again = time.After(left)
			return
		}
		run, end := context.WithCancel(ctx)
		now, stop = run, end
		go func(a ask) {
			n, err := p.play(run, a)
			if run.Err() != nil {
				return
			}
			slog.Info("No live video of this camera now", "camera", a.camera, "after", n, "why", err)
			select {
			case ended <- over{run, n > 0}:
			case <-run.Done():
			}
		}(is)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case a := <-p.want:
			if a != is {
				is = a
				begin()
			}
		case o := <-ended:
			if o.run != now || o.run.Err() != nil {
				continue
			}
			refuse[is.camera] = time.Now().Add(map[bool]time.Duration{true: 3 * time.Second, false: 5 * time.Minute}[o.played])
			begin()
		case <-again:
			begin()
		}
	}
}

func (p *Player) play(ctx context.Context, a ask) (n int, err error) {
	if a.w < 16 || a.h < 16 {
		return 0, errors.New("no room for it")
	}
	soon, done := context.WithTimeout(ctx, 30*time.Second)
	url, err := p.Stream(soon, a.camera)
	done()
	if err != nil {
		return 0, err
	}
	in, out, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	how := fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=increase:flags=fast_bilinear,format=rgba,crop=%d:%d:exact=1", perSecond, a.w, a.h, a.w, a.h)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c",
		`echo 1000 > /proc/self/oom_score_adj; ulimit -v 655360 && ulimit -f 0 && ulimit -c 0 && exec nice -n 5 "$0" "$@"`,
		p.Decoder, "-hide_banner", "-nostdin", "-loglevel", "error", "-max_pixels", "2088960", "-protocol_whitelist", "http,https,tcp,tls,crypto",
		"-rw_timeout", "15000000", "-threads", "4", "-re", "-live_start_index", "-1", "-fflags", "nobuffer", "-i", url,
		"-map", "0:v:0", "-an", "-sn", "-dn", "-vf", how, "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgba", "pipe:3")
	said := &tail{}
	cmd.Dir, cmd.Env, cmd.Stderr, cmd.ExtraFiles, cmd.WaitDelay = "/", []string{"PATH=/usr/bin:/bin", "HOME=/"}, said, []*os.File{out}, time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	err = cmd.Start()
	out.Close()
	if err != nil {
		return 0, err
	}
	defer func() { _ = cmd.Cancel(); _ = cmd.Wait() }()
	// Three pictures take turns: one on the screen, one on its way there, one being filled.
	var turn [3]*image.RGBA
	for i := range turn {
		turn[i] = image.NewRGBA(image.Rect(0, 0, a.w, a.h))
	}
	for ; ; n++ {
		m := turn[n%3]
		_ = in.SetReadDeadline(time.Now().Add(20 * time.Second))
		if _, err := io.ReadFull(in, m.Pix); err != nil {
			if why := said.String(); why != "" { // its address lets anybody watch
				return n, errors.New(strings.ReplaceAll(why, url, "its stream"))
			}
			return n, err
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		p.Show(Picture{a.camera, m})
	}
}

type tail struct{ b []byte }

func (t *tail) Write(b []byte) (int, error) {
	t.b = append(t.b, b...)
	t.b = t.b[max(len(t.b)-300, 0):]
	return len(b), nil
}
func (t *tail) String() string { return strings.TrimSpace(string(t.b)) }
