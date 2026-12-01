package bad

import (
	crand "crypto/rand" // want `engine package imports "crypto/rand"`

	"plumb.app/backend/internal/adapters"   // want `engine package imports "plumb.app/backend/internal/adapters"`
	"plumb.app/backend/internal/core/clock" // want `engine package imports "plumb.app/backend/internal/core/clock"`
	"plumb.app/backend/internal/indexer"    // want `engine package imports "plumb.app/backend/internal/indexer"`
	"plumb.app/backend/internal/protocol"   // want `engine package imports "plumb.app/backend/internal/protocol"`
	"plumb.app/backend/internal/server"     // want `engine package imports "plumb.app/backend/internal/server"`
)

// MoreImpure uses the newly banned packages.
func MoreImpure() {
	b := make([]byte, 1)
	_, _ = crand.Read(b)
	adapters.Stub()
	clock.Stub()
	indexer.Stub()
	protocol.Stub()
	server.Stub()
}
