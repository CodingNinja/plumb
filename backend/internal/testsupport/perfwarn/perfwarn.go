// Package perfwarn records timing checks as warnings. PO rule (2026-11-25): an
// assertion about HOW LONG something takes never fails a test, in land gates or
// in milestone acceptance. Over budget it logs
//
//	PERF-WARN <metric>: <measured> (budget <n>, load <1-min load avg>)
//
// appends one JSON line to .build/perf-warnings.jsonl at the repo (or worktree)
// root, and returns. Correctness deadlines (a wait for something that must
// happen, a hang guard) stay ordinary test failures; only "it finished, but too
// slowly" goes through this package. Test-only: never import it from production code.
package perfwarn

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Record is one line of .build/perf-warnings.jsonl.
type Record struct {
	Metric   string  `json:"metric"`
	Measured float64 `json:"measured"`
	Budget   float64 `json:"budget"`
	Unit     string  `json:"unit"`
	Load     string  `json:"load"`
	Test     string  `json:"test"`
	Time     string  `json:"time"`
}

// Check warns when measured is over budget. It reports whether it was over.
func Check(t testing.TB, metric string, measured, budget time.Duration) bool {
	t.Helper()
	return CheckValue(t, metric, float64(measured)/float64(time.Millisecond), float64(budget)/float64(time.Millisecond), "ms")
}

// Within warns when measured is outside [lo, hi]. It reports whether it was outside.
func Within(t testing.TB, metric string, measured, lo, hi time.Duration) bool {
	t.Helper()
	if measured >= lo && measured <= hi {
		return false
	}
	warn(t, metric, fmt.Sprintf("%v", measured), fmt.Sprintf("%v..%v", lo, hi), float64(measured)/float64(time.Millisecond), float64(hi)/float64(time.Millisecond), "ms")
	return true
}

// CheckValue warns when measured exceeds budget, for a non-duration unit (for example "files/s" inverted, or "ratio").
func CheckValue(t testing.TB, metric string, measured, budget float64, unit string) bool {
	t.Helper()
	if measured <= budget {
		return false
	}
	warn(t, metric, fmt.Sprintf("%g %s", measured, unit), fmt.Sprintf("%g %s", budget, unit), measured, budget, unit)
	return true
}

func warn(t testing.TB, metric, measured, budget string, m, b float64, unit string) {
	t.Helper()
	load := LoadAverage()
	t.Logf("PERF-WARN %s: %s (budget %s, load %s)", metric, measured, budget, load)
	rec := Record{Metric: metric, Measured: m, Budget: b, Unit: unit, Load: load, Test: t.Name(), Time: time.Now().UTC().Format(time.RFC3339)}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	path := ledgerPath()
	//plumblint:ignore repowrite test-only ledger under the repo's ignored .build folder
	if os.MkdirAll(filepath.Dir(path), 0o750) != nil {
		return
	}
	//plumblint:ignore repowrite test-only ledger under the repo's ignored .build folder
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640) //nolint:gosec // G304: the ledger path is derived from the working directory, test-only
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = f.Write(append(line, '\n')) // a failed ledger write must never fail a test
}

// ledgerPath is .build/perf-warnings.jsonl at the repo root; this package's own test swaps it.
var ledgerPath = func() string { return filepath.Join(repoRoot(), ".build", "perf-warnings.jsonl") }

// LoadAverage is the 1-minute load average, or "n/a" when the platform does not say.
func LoadAverage() string {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			return f[0]
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil {
			f := strings.Fields(strings.Trim(strings.TrimSpace(string(out)), "{}"))
			if len(f) > 0 {
				if _, err := strconv.ParseFloat(f[0], 64); err == nil {
					return f[0]
				}
			}
		}
	}
	return "n/a"
}

// repoRoot is the nearest directory above the working directory holding .git (a
// directory in the main checkout, a file in a worktree), as the other test
// helpers find the module root; it falls back to the working directory.
func repoRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if parent := filepath.Dir(dir); parent == dir {
			return wd
		}
	}
}
