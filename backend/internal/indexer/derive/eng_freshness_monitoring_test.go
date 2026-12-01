package derive

import (
	"encoding/json/v2"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/decay"
)

func TestWithMonitoringAppendsObjectAndKeepsBytes(t *testing.T) {
	in := []byte(`{"score":40,"band":"drifting"}`)
	if got, err := withMonitoring(in, ""); err != nil || string(got) != string(in) {
		t.Fatalf("no sentence must keep the bytes: %s %v", got, err)
	}
	sent := decay.Sentence(decay.Stat{N: 13, K: 8, M: 3, Lift: 2}, "Engine Trim")
	got, err := withMonitoring(in, sent)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Score      int `json:"score"`
		Monitoring struct {
			Sentence string `json:"sentence"`
			Basis    string `json:"basis"`
		} `json:"monitoring"`
	}
	if err := json.Unmarshal(got, &v); err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	if v.Score != 40 || v.Monitoring.Basis != "inferred" || v.Monitoring.Sentence != "Updated after 8 of 10 past changes to Engine Trim; 3 changes since." {
		t.Fatalf("explanation %s", got)
	}
	if _, err := withMonitoring([]byte(`[]`), sent); err == nil {
		t.Fatal("a non-object explanation is an error")
	}
}

func TestAttentionDayNumberUsesZone(t *testing.T) {
	// 2026-11-20 23:30 UTC is already 2026-11-21 in Berlin (UTC+1).
	ms := time.Date(2026, 11, 20, 23, 30, 0, 0, time.UTC).UnixMilli()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tzdata")
	}
	if dayNumber(ms, berlin) != dayNumber(ms, time.UTC)+1 {
		t.Fatal("zone must move the local day")
	}
	if dayNumber(0, time.UTC) != 0 {
		t.Fatal("unknown time is day 0")
	}
}
