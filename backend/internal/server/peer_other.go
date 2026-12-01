//go:build !darwin && !linux && !windows

package server

import (
	"fmt"
	"net"
	"runtime"
)

// CheckPeerUID refuses every peer on a platform without a peer credential check: the door fails closed.
func CheckPeerUID(net.Conn) error {
	return fmt.Errorf("%w: no peer credential check on %s", ErrPeerUnknown, runtime.GOOS)
}

// newPeerCheck is CheckPeerUID here: there is no peer process to check a signature of.
func newPeerCheck(*signatureCheck) func(net.Conn) error { return CheckPeerUID }
