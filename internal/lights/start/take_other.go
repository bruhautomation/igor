//go:build !linux

package start

// Give and Take are for devices.
func Give() (<-chan struct{}, func(), error) { return make(chan struct{}), func() {}, nil }

func Take() {}
