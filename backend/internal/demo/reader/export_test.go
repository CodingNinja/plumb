package reader_test

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/reader"
)

// TestExport rewrites fixtures-demo/responses/reader and fixtures-demo/events/reader with -update, and fails when
// the committed files differ from what the reader area answers now.
func TestExport(t *testing.T) {
	spec, err := reader.ExportSpec(hosttest.World(t))
	if err != nil {
		t.Fatal(err)
	}
	hosttest.Export(t, spec, &host.Config{}, func() []host.Area { return []host.Area{reader.New()} })
}

func init() { reader.PrimeForSynctest() }
