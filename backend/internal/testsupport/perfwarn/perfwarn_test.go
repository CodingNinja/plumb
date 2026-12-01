package perfwarn

import (
	"bufio"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOverBudgetWarnsAndRecords(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), ".build", "perf-warnings.jsonl")
	old := ledgerPath
	ledgerPath = func() string { return ledger }
	t.Cleanup(func() { ledgerPath = old })
	before := lines(t, ledger)
	if !Check(t, "perfwarn.selftest", 300*time.Millisecond, 100*time.Millisecond) {
		t.Fatal("over budget not reported")
	}
	got := lines(t, ledger)
	if len(got) != len(before)+1 {
		t.Fatalf("ledger has %d lines, want %d", len(got), len(before)+1)
	}
	var rec Record
	if err := json.Unmarshal([]byte(got[len(got)-1]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Metric != "perfwarn.selftest" || rec.Measured != 300 || rec.Budget != 100 || rec.Unit != "ms" || rec.Test != t.Name() || rec.Load == "" {
		t.Fatalf("record %+v", rec)
	}
}

func TestWithinBudgetIsSilent(t *testing.T) {
	if Check(t, "perfwarn.quiet", time.Millisecond, time.Second) {
		t.Fatal("under budget reported")
	}
	if Within(t, "perfwarn.window", time.Second, 500*time.Millisecond, 2*time.Second) {
		t.Fatal("inside window reported")
	}
}

func lines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // G304: a temp path made by this test
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		out = append(out, s.Text())
	}
	return out
}
