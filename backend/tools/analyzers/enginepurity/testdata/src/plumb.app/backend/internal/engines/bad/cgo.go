package bad // want `engine package uses cgo`

import "C"

// CgoCall exists to exercise the cgo ban.
func CgoCall() { _ = C.int(0) }
