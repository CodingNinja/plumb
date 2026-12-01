package registry

import (
	"plumb.app/backend/internal/adapters/adr"
	"plumb.app/backend/internal/adapters/agentinstr"
	"plumb.app/backend/internal/adapters/commitmsg"
	"plumb.app/backend/internal/adapters/config"
	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/manifest"
	"plumb.app/backend/internal/adapters/markdown"
	adaptermermaid "plumb.app/backend/internal/adapters/mermaid"
	"plumb.app/backend/internal/adapters/openapi"
	"plumb.app/backend/internal/adapters/source"
	adapterstests "plumb.app/backend/internal/adapters/tests"
)

// Builtins returns the adapters compiled into the backend (APP_DESIGN §10.4),
// sorted by id, each with its own version. commit-messages is virtual: it reads
// commit metadata and matches only the virtual path prefix .plumb/commits/.
// code-comments is not listed: it is a library that source and tests call.
func Builtins() []contract.Adapter {
	return []contract.Adapter{
		adr.Adapter{},
		agentinstr.Adapter{},
		commitmsg.Adapter{},
		config.Adapter{},
		manifest.Adapter{},
		markdown.Adapter{},
		adaptermermaid.Adapter{},
		openapi.Adapter{},
		source.Adapter{},
		adapterstests.Adapter{},
	}
}

// NewBuiltin returns a registry of Builtins.
func NewBuiltin() (*Registry, error) { return New(Builtins()...) }
