// Package aec is one file of TECHO5's echo cancellers (MIT License, see LICENSE-techo5), which follows
// SpeexDSP's (BSD 3-Clause License, see the NOTICE file at the top of this repository). Unchanged but
// for these shared values.
package aec

import "errors"

const (
	full    = 32768
	erleTau = 8000
)

// ErrLength is returned when microphone and reference are not of one length.
var ErrLength = errors.New("aec: mic and ref must be the same length")
