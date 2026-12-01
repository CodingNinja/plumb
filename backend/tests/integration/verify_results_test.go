// Package integration holds M0b acceptance checks that span tasks.
package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVerifyFilesHaveResults pins the M0b acceptance rule: every verify item the spike answers has a file in
// decisions/verify whose first lines carry a "Result:" line (AM1 §10).
func TestVerifyFilesHaveResults(t *testing.T) {
	dir, err := os.OpenRoot(filepath.Join("..", "..", "..", "decisions", "verify"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	for _, id := range []string{"V51", "V52", "V53", "V56", "V57", "V58", "V59"} {
		data, err := dir.ReadFile(id + ".md")
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		head := strings.SplitN(string(data), "\n", 4)
		found := false
		for _, line := range head {
			if strings.HasPrefix(line, "Result:") && len(strings.TrimSpace(strings.TrimPrefix(line, "Result:"))) > 20 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s.md has no Result line in its first lines", id)
		}
	}
}
