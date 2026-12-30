//go:build !arm64

package linux

const quickTurn = false

func turnBlocks(dst *uint32, dstBy int, src *uint32, srcBy int, n int, swap *[16]byte) {}
