package maprange_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"plumb.app/backend/tools/analyzers/maprange"
)

func TestMapRange(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), maprange.Analyzer, "maptest")
}
