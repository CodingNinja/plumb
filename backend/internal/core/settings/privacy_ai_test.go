package settings

import "testing"

// The Privacy, Advanced and AI-control keys (fp-c4): scope, kind, default, a plain description, and refused values.
func TestPrivacyAndAIKeys(t *testing.T) {
	want := map[string]struct {
		scope Scope
		kind  Kind
		def   any
	}{
		PrivacyLinkChecking:    {ScopeRepo, KindBool, false},
		PrivacyRemoteImages:    {ScopeRepo, KindBool, false},
		PrivacyPrivateMode:     {ScopeRepo, KindBool, false},
		AgentsAccess:           {ScopeRepo, KindEnum, AgentsReadPropose},
		AIOnDeviceOnly:         {ScopeRepo, KindBool, true},
		AIQueueWhenUnavailable: {ScopeService, KindEnum, AIQueue},
		AITaskClassify:         {ScopeService, KindBool, true},
		AITaskSummaries:        {ScopeService, KindBool, true},
		AITaskChangeExplain:    {ScopeService, KindBool, true},
		AITaskDuplicates:       {ScopeService, KindBool, true},
		AITaskClaimJudgement:   {ScopeService, KindBool, true},
		AITaskDecisionExtract:  {ScopeService, KindBool, true},
	}
	for name, w := range want {
		k, ok := Lookup(name)
		if !ok || k.Scope != w.scope || k.Kind != w.kind || !Equal(k.Default, w.def) || k.Reindex || k.Description == "" {
			t.Errorf("%s = %+v, want scope %s kind %s default %v, no re-index, a description", name, k, w.scope, w.kind, w.def)
		}
	}

	k, _ := Lookup(AgentsAccess)
	if got := k.Values; len(got) != 3 || got[0] != "read_propose" || got[1] != "read_only" || got[2] != "hidden" {
		t.Errorf("agents.access values = %v", got)
	}
	for _, bad := range []any{"write", "", true, 1} {
		if _, err := k.Validate(bad); err == nil {
			t.Errorf("agents.access accepted %v", bad)
		}
	}
	q, _ := Lookup(AIQueueWhenUnavailable)
	if _, err := q.Validate("later"); err == nil {
		t.Error("ai.queue_when_unavailable accepted \"later\"")
	}
	b, _ := Lookup(PrivacyLinkChecking)
	if _, err := b.Validate("yes"); err == nil {
		t.Error("privacy.link_checking accepted a string")
	}
}
