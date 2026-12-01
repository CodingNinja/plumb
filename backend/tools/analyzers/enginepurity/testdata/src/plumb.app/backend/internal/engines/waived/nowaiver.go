package waived

import (
	"time" /* want `engine package imports "time"` */ //plumblint:ignore enginepurity
)

var _ = time.Second
