//go:build !darwin

package files

// excludeFromBackup does nothing off macOS. Time Machine exists only there; Linux and Windows backup tools have no
// per-file attribute that Plumb could set portably, and a hosted deployment keeps its data outside the user's home.
func excludeFromBackup(string) error { return nil }
