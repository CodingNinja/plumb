// Command plumblint is the go vet tool that runs Plumb's own analyzers (AM1 §4.4):
//
//	go vet -vettool=$(which plumblint) ./...
package main

import (
	"golang.org/x/tools/go/analysis/unitchecker"

	"plumb.app/backend/tools/analyzers/enginepurity"
	"plumb.app/backend/tools/analyzers/maprange"
	"plumb.app/backend/tools/analyzers/repowrite"
)

func main() {
	unitchecker.Main(enginepurity.Analyzer, maprange.Analyzer, repowrite.Analyzer)
}
