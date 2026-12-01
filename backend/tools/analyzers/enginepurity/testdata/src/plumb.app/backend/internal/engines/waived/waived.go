package waived

import (
	"os" // want `engine package imports "os"`

	"time" //plumblint:ignore enginepurity duration constants only, no clock
)

// Timeout is a constant duration.
const Timeout = 5 * time.Second

// Home reads the environment.
func Home() string { return os.Getenv("HOME") }
