package enginepurity_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"plumb.app/backend/tools/analyzers/enginepurity"
)

func TestEnginePurity(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), enginepurity.Analyzer,
		"plumb.app/backend/internal/engines/good",
		"plumb.app/backend/internal/engines/bad",
		"plumb.app/backend/internal/engines/waived",
		// Outside engines, the same imports are fine: the store package itself imports os and time.
		"plumb.app/backend/internal/store",
	)
}
