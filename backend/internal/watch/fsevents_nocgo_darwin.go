//go:build darwin && !cgo

package watch

func newDefault() Backend {
	return unavailableBackend{name: "fsevents", reason: "the FSEvents backend needs cgo (built with CGO_ENABLED=0)"}
}
