package bt

import (
	"io"
	"strings"

	"github.com/bruhautomation/openigor/internal/hw/linux"
)

func lineFor(path string) (io.ReadWriteCloser, error) {
	if door, ok := strings.CutPrefix(path, "door:"); ok {
		return linux.RadioFrom(door)()
	}
	return linux.RadioFile(path)()
}
