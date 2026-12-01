package shell

import (
	"context"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
	svc "plumb.app/backend/internal/service/settings"
)

// The Privacy and Advanced panes of Settings (fp-c4; the real handlers are fp-50a and fp-50d). The demo has no data
// folder, so these answer fixed, believable facts: Plumb has sent nothing, the activity record has a few hundred rows,
// and a reset forgets the demo's own stored settings.

// demoActivityRows is how many records of activity the demo says it holds until privacy.deleteActivity runs.
const demoActivityRows = 214

// PrivacyEgress implements gen.ShellHandlers: nothing has left the demo "Mac", whatever the switches say.
func (h *handlers) PrivacyEgress(context.Context, *gen.Principal, *gen.PrivacyEgressParams) (*gen.PrivacyEgressResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	return &gen.PrivacyEgressResult{BytesSentWeek: 0, Entries: []gen.EgressEntry{}, Meta: a.meta("")}, nil
}

// PrivacyDeleteActivity implements gen.ShellHandlers: the first call deletes the demo's activity rows, later ones none.
func (h *handlers) PrivacyDeleteActivity(context.Context, *gen.Principal, *gen.PrivacyDeleteActivityParams) (*gen.PrivacyDeleteActivityResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.settingsState()
	var rows int64
	if !st.activityGone {
		rows = demoActivityRows
		st.activityGone = true
	}
	return &gen.PrivacyDeleteActivityResult{DeletedRows: rows}, nil
}

// ServiceInfo implements gen.ShellHandlers.
func (h *handlers) ServiceInfo(context.Context, *gen.Principal, *gen.ServiceInfoParams) (*gen.ServiceInfoResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	return &gen.ServiceInfoResult{
		DataDir: demoIndexLocation, IndexLocation: demoIndexLocation + "/index", LogPath: "~/Library/Logs/Plumb/plumbd.log",
		IndexBytes: 38 << 20, LedgerBytes: 412 << 10, Version: "1.0.0", Meta: a.meta(""),
	}, nil
}

// ServiceReset implements gen.ShellHandlers: the demo forgets its stored settings and says what a real reset removes.
func (h *handlers) ServiceReset(_ context.Context, _ *gen.Principal, p *gen.ServiceResetParams) (*gen.ServiceResetResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.settingsState()
	st.service, st.repos, st.activityGone = map[string]any{}, map[string]map[string]any{}, true
	v := a.settingsView(cs.ScopeService, "")
	a.emit(gen.TopicSettingsChanged, svc.TopicKey, gen.EventKindSettingsUpdatedV1, svc.View(&v, a.h.Clock().Now()))
	removed := []gen.ServiceResetKind{gen.ServiceResetKindIndex, gen.ServiceResetKindCache, gen.ServiceResetKindSettings, gen.ServiceResetKindActivity}
	if p.AlsoDeleteJudgments {
		removed = append(removed, gen.ServiceResetKindJudgments)
	}
	return &gen.ServiceResetResult{Removed: removed, RestartNeeded: true}, nil
}
