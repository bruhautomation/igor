//go:build !linux

package helper

import "errors"

func shared(int) (int, []byte, error) { return -1, nil, errors.ErrUnsupported }
