package server

import "net"

// CheckPeerUID accepts every peer on Windows, where the AF_UNIX socket has no peer credentials: the door is guarded
// by the socket file's ACL instead, inherited from the per-user data directory (AM1 §5.1;
// decisions/m0b-06-windows-peer.md).
func CheckPeerUID(net.Conn) error { return nil }

// newPeerCheck is CheckPeerUID here: there is no peer process to check a signature of.
func newPeerCheck(*signatureCheck) func(net.Conn) error { return CheckPeerUID }
