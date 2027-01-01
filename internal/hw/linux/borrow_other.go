//go:build !linux

package linux

import "errors"

func borrow() (int, error) { return 0, errors.ErrUnsupported }
