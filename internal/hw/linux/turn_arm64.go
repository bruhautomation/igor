package linux

const quickTurn = true

//go:noescape
func turnBlocks(dst *uint32, dstBy int, src *uint32, srcBy int, n int, swap *[16]byte)
