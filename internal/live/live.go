// Package live shows a camera's video as it happens. Home Assistant gives the stream, and a separate
// ffmpeg decodes it, held to a share of the memory. Where there is no ffmpeg, or a camera has no
// stream, there are still the pictures that come one by one. A system that decodes video itself can do it instead.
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
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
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
	Open    Opener // in place of ffmpeg
	Through bool   // on Android ffmpeg knows no certificates, so this program fetches for it
	Stream  func(ctx context.Context, camera string) (url string, err error)
	Show    func(Picture)
	want    chan ask
}

// Opener gives a stream's pictures, one after the other, each of w by h pixels of four bytes, for as long as
// ctx goes on.
type Opener func(ctx context.Context, url string, w, h int) (Source, error)

// Source is where they come from.
type Source interface {
	io.ReadCloser
	SetReadDeadline(time.Time) error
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
	open, said := p.Open, &tail{}
	if open == nil {
		open = func(ctx context.Context, url string, w, h int) (Source, error) { return p.decode(ctx, url, w, h, said) }
	}
	in, err := open(ctx, url, a.w, a.h)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	defer context.AfterFunc(ctx, func() { in.Close() })()
	// Three pictures take turns: one on the screen, one on its way there, one being filled.
	var turn [3]*image.RGBA
	for i := range turn {
		turn[i] = image.NewRGBA(image.Rect(0, 0, a.w, a.h))
	}
	for ; ; n++ {
		m := turn[n%3]
		_ = in.SetReadDeadline(time.Now().Add(20 * time.Second))
		if _, err := io.ReadFull(in, m.Pix); err != nil {
			_ = in.Close() // it has said all it had to
			if why := said.String(); why != "" {
				return n, errors.New(why)
			}
			return n, err
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		p.Show(Picture{a.camera, m})
	}
}

// decoding is ffmpeg at work.
type decoding struct {
	*os.File
	end func()
}

func (d decoding) Close() error { err := d.File.Close(); d.end(); return err }

func (p *Player) decode(ctx context.Context, url string, w, h int, said *tail) (Source, error) {
	said.hide = []string{url} // its address lets anybody watch
	shut := func() {}
	if p.Through {
		to, end, err := through(url)
		if err != nil {
			return nil, err
		}
		url, shut = to, end
		said.hide = append(said.hide, url)
	}
	in, out, err := os.Pipe()
	if err != nil {
		shut()
		return nil, err
	}
	how := fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=increase:flags=fast_bilinear,format=rgba,crop=%d:%d:exact=1", perSecond, w, h, w, h)
	cmd := exec.CommandContext(ctx, p.Decoder,
		"-hide_banner", "-nostdin", "-loglevel", "error", "-max_pixels", "2088960", "-protocol_whitelist", "http,https,tcp,tls,crypto",
		"-rw_timeout", "15000000", "-threads", "4", "-filter_threads", "2", "-re", "-live_start_index", "-1", "-fflags", "nobuffer", "-i", url,
		"-map", "0:v:0", "-an", "-sn", "-dn", "-vf", how, "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgba", "pipe:3")
	cmd.Dir, cmd.Env, cmd.Stderr, cmd.ExtraFiles, cmd.WaitDelay = "/", []string{"HOME=/", "MALLOC_ARENA_MAX=2"}, said, []*os.File{out}, time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	err = cmd.Start()
	out.Close()
	if err != nil {
		in.Close()
		shut()
		return nil, err
	}
	tame(cmd.Process.Pid, p.Through)
	return decoding{in, sync.OnceFunc(func() { _ = cmd.Cancel(); _ = cmd.Wait(); shut() })}, nil
}

// tame sees to it that a stream which goes wrong takes neither the memory nor the time of the rest. It is done
// from outside: a shell or a system's own program that runs short of memory can set off more trouble than it saves.
func tame(pid int, android bool) {
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte("1000"), 0)
	_ = unix.Setpriority(unix.PRIO_PROCESS, pid, 5)
	limits := map[int]uint64{unix.RLIMIT_AS: 640 << 20, unix.RLIMIT_FSIZE: 0, unix.RLIMIT_CORE: 0}
	if android { // its own library sets aside far more addresses than it uses, and it looks after an app's memory itself
		delete(limits, unix.RLIMIT_AS)
	}
	for what, most := range limits {
		_ = unix.Prlimit(pid, what, &unix.Rlimit{Cur: most, Max: most}, nil)
	}
}

// tail is the end of what ffmpeg said, without what nobody is to read.
type tail struct {
	b    []byte
	hide []string
}

func (t *tail) Write(b []byte) (int, error) {
	t.b = append(t.b, b...)
	t.b = t.b[max(len(t.b)-300, 0):]
	return len(b), nil
}
func (t *tail) String() string {
	s := string(t.b)
	for _, h := range t.hide {
		s = strings.ReplaceAll(s, h, "its stream")
	}
	return strings.TrimSpace(s)
}
