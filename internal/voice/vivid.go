package voice

import "math"

// vivid is how strongly somebody speaks, 0 to 1, for what moves with the voice. Microphones differ by a hundred times
// in what they give, and rooms in how quiet they are, so it goes by what this one has heard: 0 is the room by itself,
// and 1 the loudest of late.
type vivid struct {
	room, most float64 // in decibels
	now        float64
}

func (v *vivid) hear(rms float64) float64 {
	db := 20 * math.Log10(max(rms, .5))
	if v.most == 0 {
		v.room, v.most = db, db+24
	}
	if db < v.room {
		v.room += (db - v.room) * .1
	} else {
		v.room += min(db-v.room, 1) * .016 // under a decibel a second: a sentence is not taken for the room
	}
	if db > v.most {
		v.most += (db - v.most) * .3
	} else {
		v.most -= .03
	}
	v.most = max(v.most, v.room+16)
	is := min(max((db-v.room-5)/(v.most-v.room-5), 0), 1)
	v.now += (is - v.now) * .5
	return v.now
}
