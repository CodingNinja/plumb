//go:build !darwin

package discovery

import (
	"context"
	"path/filepath"
)

// lookPathStep resolves name on the process PATH.
func (d *Discoverer) lookPathStep(name string) step {
	return step{name: "PATH", paths: func(context.Context) []string {
		path, err := d.LookPath(name)
		if err != nil {
			return nil
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		return []string{path}
	}}
}
