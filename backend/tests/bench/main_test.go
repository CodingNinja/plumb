package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSummariseProbeSkipsMarkersAndErrors(t *testing.T) {
	csv := filepath.Join(t.TempDir(), "p.csv")
	body := "unix_ms,op,ms,error\n1,state_indexing,0,\n2,annotate,10.0,\n3,annotate,30.0,\n4,annotate,20.0,\n5,annotate,99.0,\"boom\"\n6,pick_document,1,\n"
	if err := os.WriteFile(csv, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s := summariseProbe(csv, time.Minute)
	a := s.Ops["annotate"]
	if a.N != 3 || a.Errors != 1 || a.P50 != 20 || a.Max != 30 {
		t.Fatalf("annotate = %+v", a)
	}
	if len(s.Ops) != 1 {
		t.Fatalf("markers must not be summarised: %+v", s.Ops)
	}
}

func TestLogLinesGiveStagesAndRunStart(t *testing.T) {
	st := &runState{stages: map[string]int64{}, stageAt: map[string]time.Time{}}
	st.line(`time=2026-11-27T10:01:12.858+11:00 level=INFO msg="daemon: cold index" repo=x built_before=false`)
	st.line(`time=2026-11-27T10:01:54.184+11:00 level=INFO msg="pipeline: stage published" repo=x repo=x stage=first_useful ms=41325 ingest_ms=40687`)
	st.line(`time=2026-11-27T10:01:54.184+11:00 level=INFO msg="PERF-WARN pipeline.first_useful: 41325 ms (budget 3000 ms)" repo=x`)
	st.line(`time=2026-11-27T10:02:00.000+11:00 level=INFO msg="pipeline: stage published" repo=x stage=first_useful ms=5 ingest_ms=0`)
	if st.stages["first_useful"] != 41325 || len(st.stageOrder) != 1 {
		t.Fatalf("stages = %v %v", st.stages, st.stageOrder)
	}
	if len(st.perfWarns) != 1 || !st.haveStart {
		t.Fatalf("warns %v start %v", st.perfWarns, st.haveStart)
	}
	if got := st.stageAt["first_useful"].Sub(st.runStart); got < 41*time.Second || got > 42*time.Second {
		t.Fatalf("offset %v", got)
	}
}

func TestJudgeWarnsAndNeverFails(t *testing.T) {
	r := &Result{Status: "hung", FirstUsefulMS: new(int64(41325)), NCPU: 10, Warnings: []string{}}
	r.judge()
	// first_useful over budget, the first finding not reached, and the deadline.
	if len(r.Warnings) != 3 {
		t.Fatalf("warnings = %v", r.Warnings)
	}
	ok := &Result{Status: "ok", FirstUsefulMS: new(int64(900)), FirstFindingMS: new(int64(30_000)), Warnings: []string{}}
	ok.judge()
	if len(ok.Warnings) != 0 {
		t.Fatalf("warnings = %v", ok.Warnings)
	}
	big := &Result{Status: "ok", large: true, FirstUsefulMS: new(int64(4500)), FirstFindingMS: new(int64(500_000)), Warnings: []string{}}
	big.judge()
	if len(big.Warnings) != 0 {
		t.Fatalf("large budgets: %v", big.Warnings)
	}
}
