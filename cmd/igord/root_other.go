//go:build !linux

package main

import "errors"

// Where the program is a guest, the system under it has the Wi-Fi and the radio.
func watchOver(_, _, _ string) error { return errors.ErrUnsupported }

func lend() error { return errors.ErrUnsupported }
