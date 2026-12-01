// Package gen holds the plumb.v1 contract generated from protocol/plumb.v1 (AM1 5.8): the message types, the
// op and topic tables, Bind, the protocol constants and the MCP tool definitions. Only runtime.go and the tests
// are written by hand; run `go generate ./...` in backend after editing the catalogue.
package gen

//go:generate go run plumb.app/backend/cmd/plumb-protogen -root ../../../..
