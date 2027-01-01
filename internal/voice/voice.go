// Package voice listens for the wake word, takes the speaker's own sound out of what the microphone
// hears, and carries a conversation: what was said to Home Assistant, and its answer to the speaker.
package voice

import (
	"context"
	"encoding/binary"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"

	"github.com/bruhautomation/igor/internal/audio"
	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/third_party/aec"
)

// Phase is where a conversation is.
type Phase int

const (
	Idle Phase = iota
	Listening
	Thinking
	Replying
	Failed
)

// Busy says that somebody speaks or waits for the answer.
func (p Phase) Busy() bool { return p == Listening || p == Thinking }

func (p Phase) String() string {
	return [...]string{"idle", "listening", "thinking", "replying", "failed"}[p]
}

// State is what the screen needs to know of it.
type State struct {
	Phase Phase
	Heard string // what was said
	Reply string
	Note  string // why it failed
	Say   string // what to say now, for a recording
}

// Engine is the voice side of the device.
type Engine struct {
	Set   *settings.Store
	Mix   *audio.Mixer
	Sat   *esphome.VoiceSatellite
	Full  func(url string) string // makes one of Home Assistant's own addresses whole
	Tell  func(State)
	Alarm func() bool        // whether a timer rings now
	Quiet func()             // stops it
	Chime func(key string)   // plays the sound that was chosen for a moment, by its setting
	Intro func() (done bool) // plays the owner's own sound before an announcement; false when it is to be Home Assistant's

	// Tap gets what the microphone hears, 20 ms at a time: without the speaker's own sound, and as it was;
	// and how loud the speaker was then with anything but music.
	Tap   func(s, raw []int16, played float64)
	Taken func() bool                     // somebody talks through the device: no wake word now
	Ends  func() (is, talks bool)         // whether "stop" ends a call now, and whether people talk in it
	Hang  func()                          // ends it
	Rival func(score float64) <-chan bool // asks the other devices who answers; nil when there is nobody to ask
	Mine  func(said string) bool          // takes what was said for itself: Home Assistant is told to stop

	stop *Word
	dirs []string // where the models are; the last is for the owner's own

	mu     sync.Mutex
	words  []Word
	take   *take
	is     State
	turn   int
	since  time.Time
	again  bool // the answer was a question
	url    string
	spoken bool
	ended  bool
	ears   []*ear
	halt   *ear
	remake bool
	level  float64
	voice  vivid
	erle   float64
	said   func() // what to do once the reply was heard
	last   string
	busy   float64 // the share of the time that listening takes
	wake   chan string
	fed    []int16 // what a test lets it hear
	mics   int     // how many microphones it has, and whether they work together now
	focus  bool
}

// Setup finds the wake words and offers them.
func (e *Engine) Setup(dirs ...string) {
	e.wake = make(chan string, 1)
	e.dirs = dirs
	e.know()
	for _, d := range dirs {
		if w := (Word{ID: "stop", Phrase: "stop", path: d + "/stop.tflite", cutoff: .5, window: 5, step: 10}); newEar(w, "normal") != nil {
			e.stop = &w
			break
		}
	}
	e.Sat.MaxActiveWakeWords = 2
	e.active()
	e.Set.Watch(func(k string) {
		if k == "voice.word" || k == "voice.word2" || k == "voice.sense" {
			e.mu.Lock()
			e.remake = true
			e.mu.Unlock()
			e.active()
		}
	})
	e.Sat.OnSetActiveWakeWords = func(ids []string) {
		one, two := "", ""
		if len(ids) > 0 {
			one = ids[0]
		}
		if len(ids) > 1 {
			two = ids[1]
		}
		if one != "" {
			_ = e.Set.Set("voice.word", one)
		}
		_ = e.Set.Set("voice.word2", two)
	}
	e.Sat.OnPipelineEvent = e.event
	e.Sat.OnStartRequestAccepted = func(_ uint32, bad bool) {
		if bad {
			e.fail("Home Assistant would not listen")
		}
	}
	e.Sat.OnAnnounce = e.announce
}

func (e *Engine) active() {
	e.Sat.ActiveWakeWords = nil
	for _, k := range []string{"voice.word", "voice.word2"} {
		if w := e.Set.Str(k); w != "" {
			e.Sat.ActiveWakeWords = append(e.Sat.ActiveWakeWords, w)
		}
	}
}

// Phrase is the first wake word as it is said.
func (e *Engine) Phrase() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, w := range e.words {
		if w.ID == e.Set.Str("voice.word") {
			return w.Phrase
		}
	}
	return ""
}

// State and Level are for the screen.
func (e *Engine) State() State   { e.mu.Lock(); defer e.mu.Unlock(); return e.is }
func (e *Engine) Level() float64 { e.mu.Lock(); defer e.mu.Unlock(); return e.level }

// Voice is how strongly somebody speaks now, 0 to 1, whatever the microphone is like.
func (e *Engine) Voice() float64 { e.mu.Lock(); defer e.mu.Unlock(); return e.voice.now }

// Together is how many microphones it has, and whether they work together now.
func (e *Engine) Together() (n int, focus bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mics, e.focus
}

// Health is what the listening costs and how well the echo goes, for the about page.
func (e *Engine) Health() (share, echo float64, best map[string]float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	best = map[string]float64{}
	for _, r := range e.ears {
		best[r.ID] = r.most
	}
	return e.busy, e.erle, best
}

// change has e.mu; it returns what to tell once that is let go.
func (e *Engine) change(f func(*State)) func() {
	f(&e.is)
	is := e.is
	return func() { e.Tell(is) }
}

// Run listens until ctx is done.
func (e *Engine) Run(ctx context.Context, mic hw.Mic) {
	const n = 320 // 20 ms
	b, ref := make([]int16, n), make([]int16, n)
	echo, _ := aec.NewFreq(1536, hw.MicRate)
	one := newFocus(mic)
	mics := one.count()
	bytes := make([]byte, 2*n)
	var troubled time.Time
	var worked time.Duration
	quiet, blocks := 0, 0
	var next time.Time
	var loudness past
	var asked <-chan bool // the others are asked whether this one answers
	var word string
	var held []byte // what was said meanwhile
	said := 0       // pieces until it is clear whether a "stop" in a call stood alone
	inCall := false
	var lately []int16 // what was heard just now, in a call
	begin := func(phrase string) {
		asked = nil
		e.start(phrase, false)
		if e.State().Phase == Listening {
			for i := 0; i < len(held); i += 2 * n {
				_ = e.Sat.SendAudio(held[i : i+2*n])
			}
		}
		held = nil
	}
	for ctx.Err() == nil {
		end, err := mic.Read(b)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if time.Since(troubled) > time.Minute {
				slog.Error("The microphone gives nothing", "err", err)
				troubled = time.Now()
			}
			time.Sleep(time.Second)
			continue
		}
		began := time.Now()
		one.listen(b, e.feed)
		// The sound card's clock is steady and the reading of it is not.
		if d := end.Sub(next); d > -12*time.Millisecond && d < 12*time.Millisecond {
			end = next.Add(d / 32)
		}
		next = end.Add(n * time.Second / hw.MicRate)
		if e.Set.Is("voice.mute") {
			e.mu.Lock()
			e.level, e.voice.now = 0, 0
			e.mu.Unlock()
			continue
		}
		sum := 0.
		in := b
		if e.Mix.Played(ref, end) {
			quiet = 0
		} else {
			quiet++
		}
		if quiet < 25 { // the room goes on sounding for a moment
			if out, err := echo.Process(b, ref); err == nil {
				in = out
			}
		}
		for _, v := range in {
			sum += float64(v) * float64(v)
		}
		loudness.add(math.Sqrt(sum / n))
		loud := min(math.Sqrt(sum/n)/4000, 1)
		// How near somebody is, and what the intercom sends, go by the plain average: the one is compared with devices that
		// have a single microphone, and the other is for whole conversations.
		if e.Tap != nil {
			e.Tap(in, b, e.Mix.Said(end))
		}
		in = one.turn(in, e.Set.Is("voice.focus"), quiet >= 25, asked != nil || e.State().Phase != Idle)
		e.mu.Lock()
		e.level += (loud - e.level) * .4
		e.voice.hear(math.Sqrt(sum / n))
		if e.remake {
			e.remake, e.ears = false, nil
			for _, w := range e.words {
				if w.ID == e.Set.Str("voice.word") || w.ID == e.Set.Str("voice.word2") {
					if r := newEar(w, e.Set.Str("voice.sense")); r != nil {
						e.ears = append(e.ears, r)
					}
				}
			}
			if e.stop != nil && e.halt == nil {
				e.halt = newEar(*e.stop, "normal")
			}
		}
		phase, late := e.is.Phase, time.Since(e.since)
		ears, halt := e.ears, e.halt
		taking := e.taking(in)
		e.mu.Unlock()
		if taking {
			continue
		}

		for i, v := range in {
			binary.LittleEndian.PutUint16(bytes[2*i:], uint16(v))
		}
		if asked != nil {
			held = append(held, bytes...)
			select {
			case mine := <-asked:
				if asked = nil; mine {
					begin(word)
				} else {
					held = nil
					slog.Info("Another device answers")
				}
			default:
			}
			continue
		}
		switch phase {
		case Listening:
			if e.Sat.SendAudio(bytes) != nil {
				e.fail("No connection to Home Assistant")
			} else if late > 20*time.Second {
				_ = e.Sat.EndAudio()
				e.fail("")
			}
		case Thinking:
			if late > 45*time.Second {
				e.fail("Home Assistant took too long")
			}
		}
		ends, talks := false, false
		if e.Ends != nil {
			ends, talks = e.Ends()
		}
		if ends && !inCall && halt != nil {
			halt.d.Reset() // it last listened some time ago
		}
		if inCall = ends; ends {
			lately = append(lately[min(n, max(0, len(lately)-since*n)):], in...)
		} else {
			said, lately = 0, nil
		}
		if ringing := e.Alarm(); (ringing || phase == Replying || ends) && halt != nil {
			if halt.hear(in) {
				switch {
				case ringing || phase == Replying:
					slog.Info("Heard stop")
					if ringing {
						e.Quiet()
					}
					e.Cancel()
				case talks:
					said = after
				default:
					slog.Info("Heard stop, for a call that had not begun")
					e.Hang()
				}
			} else if said > 0 {
				if said--; said == 0 && loudness.alone() {
					slog.Info("Heard stop, in a call")
					e.Hang()
				}
			}
			if ends { // "stop" is only known with silence before it, and after the wake word there is none
				for _, r := range ears {
					if r.hear(in) {
						halt.d.Reset()
						halt.hear(lately)
					}
				}
			}
		}
		if phase != Listening && phase != Thinking && (e.Taken == nil || !e.Taken()) {
			for _, r := range ears {
				if r.hear(in) {
					slog.Info("Heard the wake word", "word", r.ID)
					if e.Alarm() {
						e.Quiet()
					}
					held = nil
					if word = r.Phrase; e.Rival != nil && phase != Replying {
						asked = e.Rival(loudness.score())
					}
					if asked == nil {
						begin(word)
					}
					break
				}
			}
		}
		select {
		case p := <-e.wake:
			held = nil
			begin(p)
		default:
		}
		worked += time.Since(began)
		if blocks++; blocks == 250 {
			if one.on && worked > 3500*time.Millisecond { // of five seconds: sooner or later it would come too late
				slog.Warn("This device is too slow for its microphones to work together", "share", worked.Seconds()/5)
				one.mic = nil
			}
			e.mu.Lock()
			e.busy, e.erle = worked.Seconds()/5, echo.ERLE()
			e.mics, e.focus = mics, one.on && one.mic != nil
			e.mu.Unlock()
			worked, blocks = 0, 0
		}
	}
}

// past is how loud the last three seconds were.
type past struct {
	is [150]float64
	n  int
}

func (p *past) add(v float64) { p.is[p.n%len(p.is)] = v; p.n++ }

// after is how long it is quiet after a "stop" that is meant for the device, in pieces of 20 ms.
const after = 20

// since is how much of what was just said is heard again when the wake word was: a "stop" right after it has begun by then.
const since = 5

// alone says whether the voice ended with the word that was heard that long ago. In "stop running" it goes on,
// and people who talk to each other say that often.
func (p *past) alone() bool {
	if p.n < len(p.is) {
		return false
	}
	word, then := 0., 0.
	for i := 1; i <= 55; i++ {
		v := p.is[(p.n-i)%len(p.is)]
		if i <= after {
			then += v / after
		} else {
			word = max(word, v)
		}
	}
	return then < .3*word
}

// score is how far the last second's voice stands out of the room, in decibels. It does not depend on
// how sensitive a microphone is, so that different devices can be compared.
func (p *past) score() float64 {
	have := min(p.n, len(p.is))
	if have < 50 {
		return 0
	}
	var all, last []float64
	for i := 1; i <= have; i++ {
		v := p.is[(p.n-i)%len(p.is)]
		if all = append(all, v); i <= 50 {
			last = append(last, v)
		}
	}
	slices.Sort(all)
	slices.Sort(last)
	return 20 * math.Log10((last[len(last)*9/10]+1)/(all[len(all)/10]+1))
}

// Feed lets it hear something besides the room, for tests that nobody has to be there for: 16-bit
// samples at the microphone's rate. An empty one ends what was fed before.
func (e *Engine) Feed(s []int16) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(s) == 0 {
		e.fed = nil
		return
	}
	e.fed = append(e.fed, s...)
}

// feed adds it to what was heard.
func (e *Engine) feed(b []int16) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := min(len(b), len(e.fed))
	for i, v := range e.fed[:n] {
		b[i] = int16(max(min(int(b[i])+int(v), math.MaxInt16), math.MinInt16))
	}
	if e.fed = e.fed[n:]; len(e.fed) == 0 {
		e.fed = nil
	}
}

// Talk begins a conversation without the wake word.
func (e *Engine) Talk() {
	if p := e.State().Phase; p == Listening || p == Thinking {
		e.Cancel()
		return
	}
	select {
	case e.wake <- "":
	default:
	}
}

func (e *Engine) start(phrase string, follow bool) {
	if e.Set.Is("voice.mute") {
		return
	}
	e.Mix.StopSpeech()
	e.Mix.Hush(true)
	if !e.Sat.Subscribed() {
		e.fail("No connection to Home Assistant")
		return
	}
	_ = e.Sat.StopTurn()
	e.mu.Lock()
	e.turn++
	e.since, e.again, e.url, e.spoken, e.ended, e.said = time.Now(), false, "", false, false, nil
	tell := e.change(func(s *State) { *s = State{Phase: Listening} })
	e.mu.Unlock()
	tell()
	if e.chimes() {
		e.chime("sound.heard")
	}
	if err := e.Sat.StartTurn(phrase, &api.VoiceAssistantAudioSettings{NoiseSuppressionLevel: 2, AutoGain: 15, VolumeMultiplier: 1}); err != nil {
		slog.Warn("A turn could not begin", "err", err)
		e.fail("No connection to Home Assistant")
	}
}

func (e *Engine) chime(key string) {
	if e.Chime != nil {
		e.Chime(key)
	}
}

// chimes says whether it may answer with a sound of its own.
func (e *Engine) chimes() bool {
	return e.Set.Is("voice.sound") && !(e.Set.Is("night.quiet") && e.Set.Night(time.Now()))
}

// Cancel ends whatever is going on.
func (e *Engine) Cancel() {
	e.mu.Lock()
	was := e.is.Phase
	e.turn++
	e.said = nil
	tell := e.change(func(s *State) { *s = State{} })
	if e.take != nil {
		close(e.take.done)
		e.take = nil
	}
	e.mu.Unlock()
	if was != Idle {
		_ = e.Sat.StopTurn()
		_ = e.Sat.AnnounceFinished(true)
	}
	e.Mix.StopSpeech()
	e.Mix.Hush(false)
	tell()
}

func (e *Engine) fail(why string) {
	e.mu.Lock()
	e.turn++
	n := e.turn
	tell := e.change(func(s *State) { s.Phase, s.Note = Failed, why })
	if why == "" {
		tell = e.change(func(s *State) { *s = State{} })
	}
	e.mu.Unlock()
	_ = e.Sat.StopTurn()
	e.Mix.Hush(false)
	tell()
	if why == "" {
		return
	}
	slog.Warn("The conversation ended", "why", why)
	e.chime("sound.sorry")
	time.AfterFunc(4*time.Second, func() { e.idle(n) })
}

// idle puts the conversation away, unless another one has begun.
func (e *Engine) idle(turn int) {
	e.mu.Lock()
	if e.turn != turn {
		e.mu.Unlock()
		return
	}
	tell := e.change(func(s *State) { *s = State{} })
	e.mu.Unlock()
	e.Mix.Hush(false)
	tell()
}

func (e *Engine) event(ev esphome.PipelineEvent) {
	e.mu.Lock()
	if e.is.Phase == Idle || e.is.Phase == Failed {
		e.mu.Unlock()
		return
	}
	var after []func()
	do := func(f func()) { after = append(after, f) }
	n := e.turn
	switch ev.Type {
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_VAD_END:
		if e.is.Phase == Listening {
			e.since = time.Now()
			do(e.change(func(s *State) { s.Phase = Thinking }))
		}
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_END:
		e.since = time.Now()
		if e.Mine != nil && e.Mine(ev.Data["text"]) { // it was for this device, not for Home Assistant
			do(e.Cancel)
			break
		}
		do(e.change(func(s *State) { s.Phase, s.Heard = Thinking, ev.Data["text"] }))
		if e.chimes() {
			do(func() { e.chime("sound.done") })
		}
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_INTENT_END:
		e.again = ev.Data["continue_conversation"] == "1"
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_START:
		do(e.change(func(s *State) { s.Phase, s.Reply = Replying, ev.Data["text"] }))
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_END:
		if u := ev.Data["url"]; u != "" && !e.spoken {
			e.spoken = true
			do(func() { go e.reply(n, u) })
		}
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_RUN_END:
		e.ended = true
		if !e.spoken { // there is nothing to say
			do(func() { time.AfterFunc(1500*time.Millisecond, func() { e.idle(n) }) })
		}
	case api.VoiceAssistantEvent_VOICE_ASSISTANT_ERROR:
		code, why := ev.Data["code"], ev.Data["message"]
		switch code {
		case "stt-no-text-recognized", "duplicate_wake_up_detected", "wake-word-timeout":
			why = "I did not catch that"
			if code != "stt-no-text-recognized" {
				why = ""
			}
		case "":
			why = "Something went wrong"
		}
		do(func() { e.fail(why) })
	}
	e.mu.Unlock()
	for _, f := range after {
		f()
	}
}

// play says a sound to the end; it answers whether it was heard whole.
func (e *Engine) play(url string) bool {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	s, err := audio.Open(ctx, e.Full(url))
	if err != nil {
		slog.Error("A reply could not be played", "err", err)
		return false
	}
	over := make(chan bool, 1)
	e.Mix.Speech(s, func(whole bool) { over <- whole })
	return <-over
}

func (e *Engine) reply(turn int, url string) {
	whole := e.play(url)
	_ = e.Sat.AnnounceFinished(true)
	e.mu.Lock()
	same, again := e.turn == turn, e.again
	e.mu.Unlock()
	if !same {
		return
	}
	if whole && again && e.Set.Is("voice.follow") {
		time.Sleep(150 * time.Millisecond)
		e.start("", true)
		return
	}
	e.Mix.Hush(false)
	stay := time.Second
	if e.Set.Is("voice.words") {
		stay = time.Duration(e.Set.Num("voice.stay") * float64(time.Second))
	}
	e.mu.Lock()
	if e.turn != turn {
		e.mu.Unlock()
		return
	}
	// The words stay a little; the microphone is free again.
	e.mu.Unlock()
	time.AfterFunc(stay, func() { e.idle(turn) })
}

func (e *Engine) announce(a esphome.Announce) {
	go func() {
		e.Mix.StopSpeech()
		e.Mix.Hush(true)
		e.mu.Lock()
		e.turn++
		n := e.turn
		tell := e.change(func(s *State) { *s = State{Phase: Replying, Reply: a.Text} })
		e.mu.Unlock()
		tell()
		ok := true
		if a.PreannounceMediaID != "" && (e.Intro == nil || !e.Intro()) {
			ok = e.play(a.PreannounceMediaID)
		}
		e.mu.Lock()
		same := e.turn == n
		e.mu.Unlock()
		if a.MediaID != "" && ok && same {
			ok = e.play(a.MediaID)
		}
		_ = e.Sat.AnnounceFinished(ok)
		e.mu.Lock()
		same = e.turn == n
		e.mu.Unlock()
		if !same {
			return
		}
		if a.StartConversation {
			e.start("", true)
			return
		}
		e.Mix.Hush(false)
		time.AfterFunc(2*time.Second, func() { e.idle(n) })
	}()
}
