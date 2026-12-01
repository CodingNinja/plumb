package repowrite_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"plumb.app/backend/tools/analyzers/repowrite"
)

func TestRepoWrite(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), repowrite.Analyzer,
		"plumb.app/backend/internal/service",
		"plumb.app/backend/internal/store",
		"plumb.app/backend/internal/spool",
		"plumb.app/backend/internal/datadir",
	)
}
