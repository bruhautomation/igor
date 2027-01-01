//go:build !linux

package live

// Nothing else starts ffmpeg: Apple's systems decode video themselves.
func tame(int, bool) {}
