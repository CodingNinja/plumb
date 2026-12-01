//go:build !darwin || !cgo

package qos

import "errors"

// lowerThread has no portable equivalent of macOS's QoS classes.
func lowerThread() error { return errors.ErrUnsupported }

func threadClass() (current, utility int) { return 0, -1 }
