//go:build !darwin || !cgo

package server

// defaultVerifier is nil without the Security framework: the signature check is off and says so in the log; the
// uid check still runs.
func defaultVerifier() CodeVerifier { return nil }

// peerProcessInfo has nothing to read without the Security framework.
func peerProcessInfo(uintptr) (PeerProcess, error) { return PeerProcess{}, nil }
