//go:build !darwin && !linux && !windows

package watch

func newDefault() Backend {
	return unavailableBackend{name: "none", reason: "no file watching backend for this OS; reconcile by polling"}
}
