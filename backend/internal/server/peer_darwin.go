package server

import "golang.org/x/sys/unix"

// peerUID reads the peer's effective uid with LOCAL_PEERCRED.
func peerUID(fd uintptr) (uint32, error) {
	cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, err
	}
	return cred.Uid, nil
}
