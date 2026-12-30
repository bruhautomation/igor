//go:build !arm64

package paint

const quickBlend = false

func blendRow(dst, under, over *uint32, n int, a uint64) {}
