package good

import (
	"plumb.app/backend/internal/engines/waived"
	"plumb.app/backend/internal/markdown/lang"
)

// Detect uses a pure M3a package and a sibling engine package, both allowed.
func Detect() (string, string) { return lang.Detect(), waived.Home() }
