package paint

import (
	"image"
	"math"
)

func boxOf(x0, y0, x1, y1 float32) image.Rectangle {
	return image.Rect(int(math.Floor(float64(x0))), int(math.Floor(float64(y0))), int(math.Ceil(float64(x1))), int(math.Ceil(float64(y1))))
}

// Box is a rectangle of whole pixels around one that is not.
func Box(x, y, w, h float32) image.Rectangle { return boxOf(x, y, x+w, y+h) }
