//go:build darwin || linux

package server

import (
	"fmt"
	"net"
	"os"
)

// CheckPeerUID is the local door's authentication (AM1 §5.1): the peer of a Unix socket connection must run as the
// daemon's own user. It returns ErrPeerUnknown when the credentials cannot be read, ErrPeerForbidden for another
// user.
func CheckPeerUID(c net.Conn) error {
	_, err := checkPeer(c, false)
	return err
}

// newPeerCheck is the uid check followed by the code signature check of sc (decisions/fp-57-peer-policy.md).
func newPeerCheck(sc *signatureCheck) func(net.Conn) error {
	return func(c net.Conn) error {
		p, err := checkPeer(c, sc.active())
		if err != nil {
			return err
		}
		return sc.check(p)
	}
}

// checkPeer runs the uid check and, when withProcess is set, also reads the peer's process for the signature check.
func checkPeer(c net.Conn, withProcess bool) (PeerProcess, error) {
	var p PeerProcess
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return p, fmt.Errorf("%w: %T is not a Unix socket connection", ErrPeerUnknown, c)
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return p, fmt.Errorf("%w: %w", ErrPeerUnknown, err)
	}
	var (
		uid  uint32
		cerr error
		perr error
	)
	if err := raw.Control(func(fd uintptr) {
		uid, cerr = peerUID(fd)
		if cerr == nil && withProcess {
			p, perr = peerProcessInfo(fd)
		}
	}); err != nil {
		return p, fmt.Errorf("%w: %w", ErrPeerUnknown, err)
	}
	if cerr != nil {
		return p, fmt.Errorf("%w: %w", ErrPeerUnknown, cerr)
	}
	if int64(uid) != int64(os.Getuid()) {
		return p, fmt.Errorf("%w: peer uid %d", ErrPeerForbidden, uid)
	}
	if perr != nil {
		// An unreadable process is the signature check's to judge (refused in strict, logged in warn): pid 0 is
		// never cached and no verifier can resolve its empty token.
		return PeerProcess{}, nil
	}
	return p, nil
}
