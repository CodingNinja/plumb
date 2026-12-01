package shell

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo answers the Privacy and Advanced ops: nothing sent, activity deleted once, info filled, reset says what went.
func TestPrivacyAndServiceOps(t *testing.T) {
	r := newRig(t, &host.Config{})

	var eg gen.PrivacyEgressResult
	r.must(gen.MethodPrivacyEgress, map[string]any{}, &eg)
	if eg.BytesSentWeek != 0 || len(eg.Entries) != 0 {
		t.Fatalf("egress: %+v, want nothing sent", eg)
	}

	var del gen.PrivacyDeleteActivityResult
	r.must(gen.MethodPrivacyDeleteActivity, map[string]any{"_meta": r.writeMeta()}, &del)
	first := del.DeletedRows
	r.must(gen.MethodPrivacyDeleteActivity, map[string]any{"_meta": r.writeMeta()}, &del)
	if first == 0 || del.DeletedRows != 0 {
		t.Fatalf("deleteActivity: first %d then %d, want rows then none", first, del.DeletedRows)
	}

	var info gen.ServiceInfoResult
	r.must(gen.MethodServiceInfo, map[string]any{}, &info)
	if info.DataDir == "" || info.LogPath == "" || info.Version == "" || info.IndexBytes == 0 {
		t.Fatalf("info: %+v", info)
	}

	var rs gen.ServiceResetResult
	r.must(gen.MethodServiceReset, map[string]any{"also_delete_judgments": true, "_meta": r.writeMeta()}, &rs)
	if !rs.RestartNeeded || rs.Removed[len(rs.Removed)-1] != gen.ServiceResetKindJudgments {
		t.Fatalf("reset: %+v", rs)
	}

	var sc gen.SettingsSchemaResult
	r.must(gen.MethodSettingsSchema, map[string]any{}, &sc)
	found := false
	for _, k := range sc.Keys {
		if k.Key == "agents.access" {
			found = len(k.Values) == 3 && k.Values[0] == "read_propose" && k.Description != ""
		}
	}
	if !found {
		t.Fatal("settings.schema does not list agents.access with its three values and a description")
	}
}
