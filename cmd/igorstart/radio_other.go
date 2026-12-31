//go:build !linux

package main

import "errors"

func radio(string) error { return errors.New("only on the device") }
