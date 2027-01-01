package kin

import "math"

// Two devices that hear each other are a ring: what one's microphone takes, the other's speaker gives, and
// so on. It howls as soon as it comes back louder than it went. The echo canceller alone cannot prevent
// that: it needs seconds to learn a room, and knows nothing of another device in the same one. So:
//
//   - Nothing is sent until the chimes at the beginning are over at both ends.
//   - A device sends or plays, never both: whoever speaks has the line until they pause. The other one
//     gets it as soon as its own speaker and the room are silent, or, where the canceller has proven
//     itself, by simply speaking for a moment.
//   - Where two devices stand in earshot, the one's microphone hears the other's speaker. Each notices that
//     what comes was heard here before, and gets quieter until the ring is broken.
const (
	calm  = 45 // pieces of 20 ms from the beginning of a call for the chimes
	pause = 15 // that one may pause and keep the line
	room  = 12 // that a room goes on sounding
	there = 10 // from their last sound's coming to its being heard here
	early = 3  // sent from before a voice was noticed, or its beginning would be missing
	sure  = 12 // of a voice before one takes the line from the other
	firm  = 50 // before that one can lose it again
	shy   = 150
	even  = 40 // who has had the line for less began at the same time

	ringing  = .35 // of a sound that may come back
	quietest = .1
	over     = 3.   // times what is left of an echo is a voice
	fades    = .75  // what a room keeps of a sound for 20 ms
	alike    = .5   // is what comes back to what was sent
	rises    = 1.02 // every tenth of a second without it
	certain  = 5    // times in a row, always as late: the vowels of one voice are alike too, but never for long

	spoken = 3500. // how loud a voice is sent: as loud as a reply
	usual  = 350.  // what a microphone makes of one, until this one has heard somebody
	utmost = 20.   // times louder
	hush   = 900.  // but not so much that the room itself is loud: it goes out only as long as somebody speaks
	summit = 27000 // of a sample
)

// talker is how loud people are at this microphone. One takes them at a tenth or a hundredth of what a speaker needs, and
// somebody across the room is quieter still.
type talker struct{ level float64 }

func (t *talker) heard(level float64) {
	if t.level == 0 {
		t.level = usual
	}
	// It goes to what a fifth of a voice is louder than, in steps of the same size however far that is: a bang moves it
	// little, and a while of speaking brings it back from anywhere.
	if level > t.level {
		t.level *= 1.06
	} else {
		t.level /= 1.015
	}
}

// boost is how many times louder it goes out.
func (t *talker) boost(floor float64) float64 {
	return max(min(spoken/max(t.level, 1), utmost, hush/max(floor, 1)), .5)
}

// rumble takes off what is below a voice. A microphone hears much of it, and a small speaker cannot play it.
type rumble struct{ x, y [2]float64 }

func (r *rumble) off(s []int16) []int16 {
	// a Butterworth filter of the second order, at 130 of 16000 a second
	const b0, a1, a2 = .964544, -1.927831, .930347
	out := make([]int16, len(s))
	for i, v := range s {
		x := float64(v)
		y := b0*(x-2*r.x[0]+r.x[1]) - a1*r.y[0] - a2*r.y[1]
		r.x, r.y = [2]float64{x, r.x[0]}, [2]float64{y, r.y[0]}
		out[i] = int16(max(min(y, 32767), -32768))
	}
	return out
}

// tide tells a voice from what a room always sounds like.
type tide struct{ floor float64 }

func (t *tide) voice(level float64) bool {
	is := level > max(2.2*t.floor, 45)
	if level < t.floor {
		t.floor += (level - t.floor) * .3
	} else {
		t.floor = max(t.floor, 5) * 1.005
	}
	return is
}

// line is whose turn it is, and how loud. All of it is counted in pieces of 20 ms.
type line struct {
	here, far, come tide
	hum             rumble
	hiss            tide // what is left of the room without it
	talks           talker
	comes, goes     talker // how loud the other one comes, and this one is sent
	first           bool   // of two that begin at once, this one goes on
	only            bool   // it only listens
	calm            int
	mine            bool
	held            int // how long it is mine
	left            int // until a pause gives it away
	took            bool
	theirs, run     int // their voice: until it is over, and how long it goes on
	tail            int // until the room is silent after the speaker
	shy             int
	trust           float64 // what the canceller leaves of an echo, 1 for all of it
	near            int
	clear           float64 // how clearly somebody is heard here just now, over the room
	clearer         float64 // and there, as they said
	told            int     // for how long that holds
	loud, leak      float64 // the speaker, as long as the room goes on sounding, and how much of that is left here
	late            [early][]int16
	open            float64

	mic, sent trail
	back      match
	gain      float64     // of what is sent
	waits     int         // pieces of theirs that are still to be played
	plays     float32     // the share of what comes that is played
	went      [40]float64 // how loud that was, the last piece at the end
	loop      int         // while it is certain that it comes back
	n         int
}

// begin is a new call. What is known of the room stays.
func (l *line) begin(first, only bool) {
	*l = line{here: l.here, hum: l.hum, hiss: l.hiss, talks: l.talks, first: first, only: only, calm: calm, trust: 1, leak: 1, gain: 1, plays: 1}
}

// idle is a piece from the microphone while there is no call: that is how one gets to know the room.
func (l *line) idle(s []int16) {
	l.here.voice(loudness(s))
	l.hiss.voice(loudness(l.hum.off(s)))
}

func loudness(s []int16) float64 {
	sum := 0.
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(max(len(s), 1)))
}

// say takes a piece from the microphone, without the speaker's own sound and as it was, and how loud the
// speaker was then. It gives what to send, which is silence unless it is this one's turn.
func (l *line) say(s, raw []int16, played float64) []int16 {
	level, clean := loudness(s), l.hum.off(s)
	l.loud = max(played, l.loud*fades)
	if l.loud > 45 {
		is := min(level/l.loud, 1)
		if l.leak += (is - l.leak) * .004; is < l.leak {
			l.leak += (is - l.leak) * .02
		}
	}
	if l.far.voice(played) {
		l.tail = room
		left := min(level/max(loudness(raw), 1), 1)
		if l.trust += (left - l.trust) * .01; left < l.trust {
			l.trust += (left - l.trust) * .02
		}
		if expected := l.leak * l.loud; level > 45 && level > over*expected {
			l.near++
		} else {
			l.near = max(l.near-1, 0)
		}
	} else if l.near = 0; l.tail > 0 {
		l.tail--
	}
	l.shy, l.told = max(l.shy-1, 0), max(l.told-1, 0)
	l.clear = max((level-1.5*l.leak*l.loud)/max(l.here.floor, 10), l.clear*.95) // an echo is nobody
	voice := false
	if l.tail == 0 || l.mine {
		voice = l.here.voice(level)
		l.hiss.voice(loudness(clean))
	}
	if l.loop > 0 { // what comes back from another speaker in this room is nobody speaking
		l.loop--
		at, back := len(l.went)-1-l.back.lag*thin/frame, 0.
		for _, v := range l.went[max(at-1, 0):min(at+3, len(l.went))] {
			back = max(back, v)
		}
		voice = voice && level > 1.5*l.back.gain*back
	}
	l.mic.add(s)
	if l.theirs > 0 {
		if l.theirs--; l.theirs == 0 {
			l.run = 0
		}
	}
	copy(l.late[:], l.late[1:])
	l.late[early-1] = clean

	switch {
	case l.only:
	case l.calm > 0:
		l.calm--
	case l.mine:
		l.held++
		if l.left--; voice {
			l.left = pause
		}
		if over := l.run >= 5 && !(l.took && l.held < firm); l.left <= 0 {
			l.mine = false
		} else if over && (l.held > even || l.yields()) {
			l.mine, l.shy, l.open = false, shy, 0
		}
	case voice && l.tail == 0 && l.theirs == 0 && !l.farther(.5):
		l.mine, l.took, l.held, l.left = true, false, 0, pause
	case l.near >= sure && l.trust < .3 && l.shy == 0 && !l.farther(.5):
		l.mine, l.took, l.held, l.left, l.near = true, true, 0, pause, 0
	}
	if l.mine && voice {
		l.talks.heard(loudness(clean))
	}
	out, want, up := make([]int16, len(s)), 0., 1.
	if l.mine {
		if l.talks.level == 0 {
			l.talks.level = usual
		}
		up = l.talks.boost(l.hiss.floor)
		top := 1.
		for _, piece := range l.late { // the loudest is known before it goes out
			for _, v := range piece {
				top = max(top, math.Abs(float64(v)))
			}
		}
		want = min(up*l.gain, summit/top)
	}
	if l.open > 0 || want > 0 {
		g, step := l.open, (want-l.open)/float64(len(s))
		for i, v := range l.late[0] {
			g += step
			out[i] = int16(max(min(float64(v)*g, 32767), -32768))
		}
	}
	l.open = want
	if l.mine && voice {
		l.goes.heard(loudness(out))
	}
	l.sent.add(out)
	copy(l.went[:], l.went[1:])
	l.went[len(l.went)-1] = loudness(out)
	if l.n++; l.mine && l.n%5 == 0 {
		// What was sent and comes back 40 to 700 ms later came from another device's speaker.
		if l.back.found(&l.mic, &l.sent, 80, 1400, alike) >= certain {
			l.gain, l.loop = max(min(l.gain, ringing/(l.back.gain*up)), quietest/up), 100
		} else {
			l.gain = min(l.gain*rises, 1)
		}
	}
	return out
}

// farther says that the other device hears somebody that much better than this one does. Through an open door it may well be
// the same person, and then it is the other's turn.
func (l *line) farther(share float64) bool { return l.told > 0 && l.clear < share*l.clearer }

// yields is which of two that began at the same time lets the other go on.
func (l *line) yields() bool {
	if l.told > 0 && (l.farther(.7) || l.clear > 1.4*l.clearer) {
		return l.farther(.7)
	}
	return !l.first
}

// tells is how clearly somebody is heard here, now and then while the other needs to know.
func (l *line) tells() (float64, bool) { return l.clear, l.mine && l.n%3 == 0 }

// hears is what the other tells.
func (l *line) hears(clear float64) { l.clearer, l.told = clear, pause }

// hear takes what comes from the other, and changes it to what is to be played. deaf is a microphone that
// is off: then it is never this one's turn.
func (l *line) hear(s []float32, deaf bool) {
	sum := 0.
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	if deaf {
		l.mine, l.open = false, 0
	}
	if level := math.Sqrt(sum / float64(max(len(s), 1))); l.come.voice(level) {
		l.comes.heard(level)
		l.theirs = there + max(l.waits-least, 0)
		l.run++
	}
	want := float32(1)
	if l.mine {
		want = 0
	}
	g, step := l.plays, (want-l.plays)/float32(max(len(s), 1)) // over a piece, or each turn would click
	for i := range s {
		g += step
		s[i] *= g
	}
	l.plays = want
}

const (
	thin   = 8    // of 16 kHz: enough to know a sound again
	window = 1024 // half a second of that
)

// trail is what a microphone or a speaker did last, thinned.
type trail struct {
	s    [window + 1400]float32
	last float32
}

func (t *trail) add(s []int16) {
	n := len(s) / thin
	copy(t.s[:], t.s[n:])
	for i := range n {
		sum := float32(0)
		for _, v := range s[i*thin : (i+1)*thin] {
			sum += float32(v)
		}
		sum /= thin
		t.s[len(t.s)-n+i] = sum - .9*t.last // the low tones of a voice are all alike
		t.last = sum
	}
}

// match looks for a sound in what was before.
type match struct {
	lag, times int
	gain       float64
}

// found says how many times in a row the last half second of now was the same as past from to until back,
// always as far back.
func (m *match) found(now, past *trail, from, to int, like float64) int {
	a := now.s[len(now.s)-window:]
	var aa, bb float64
	for _, v := range a {
		aa += float64(v) * float64(v)
	}
	at := len(past.s) - window - from
	for _, v := range past.s[at : at+window] {
		bb += float64(v) * float64(v)
	}
	const faint = window * 6 * 6
	best, lag, gain := 0., 0, 0.
	for l := from; l <= to && aa > faint; l++ {
		b := past.s[at : at+window]
		if bb > faint {
			var s0, s1, s2, s3 float32
			for i := 0; i+3 < window; i += 4 {
				s0 += a[i] * b[i]
				s1 += a[i+1] * b[i+1]
				s2 += a[i+2] * b[i+2]
				s3 += a[i+3] * b[i+3]
			}
			if ab := float64(s0 + s1 + s2 + s3); ab > 0 && ab*ab > best*best*aa*bb {
				best, lag, gain = ab/math.Sqrt(aa*bb), l, ab/bb
			}
		}
		if at--; at >= 0 {
			in, out := float64(past.s[at]), float64(past.s[at+window])
			bb += in*in - out*out
		}
	}
	if best < like {
		m.times = 0
		return 0
	}
	if d := lag - m.lag; d < -2 || d > 2 {
		m.times = 0
	}
	m.lag, m.gain = lag, gain
	m.times++
	return m.times
}
