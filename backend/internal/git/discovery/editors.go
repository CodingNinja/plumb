package discovery

import (
	"context"
	"path/filepath"
	"sync"
)

// DiscoverEditors finds the editor CLIs of editorNames: the login shell first (the user's PATH), then the known
// install locations of the OS, then the process PATH. Missing editors are absent from the result. A GUI app's own PATH
// is minimal, which is why this runs through the shell.
func (d *Discoverer) DiscoverEditors(ctx context.Context) map[string]string {
	var mu sync.Mutex
	found := map[string]string{}
	var wg sync.WaitGroup
	for _, name := range editorNames {
		wg.Go(func() {
			if path := d.findEditor(ctx, name); path != "" {
				mu.Lock()
				found[name] = path
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return found
}

func (d *Discoverer) findEditor(ctx context.Context, name string) string {
	candidates := []string{d.shellFind(ctx, name)}
	candidates = append(candidates, editorFallbacks(d.Getenv)[name]...)
	if path, err := d.LookPath(name); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			candidates = append(candidates, abs)
		}
	}
	for _, path := range candidates {
		if path != "" && filepath.IsAbs(path) && d.isFile(path) && d.gate(ctx, path) {
			return path
		}
	}
	return ""
}
