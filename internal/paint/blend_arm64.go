package paint

const quickBlend = true

//go:noescape
func blendRow(dst, under, over *uint32, n int, a uint64)
