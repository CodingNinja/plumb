package rules

import (
	"context"
	"slices"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/service/kit"
)

// settingsReader is what the runtime serves for settings.get (the daemon and the demo host implement it); a runtime
// without it has no checks turned off.
type settingsReader interface {
	Settings(ctx context.Context, scope cs.Scope, repoID string) (cs.View, error)
}

// ChecksOff reads checks.off from the service settings: the rule names the user turned off in Settings > Checks.
// Every count that must agree with the findings view (Findings, Today, Systems, the Agents badge) reads it here and
// then applies IsOff, so one rule decides what is left out.
func ChecksOff(ctx context.Context, rt kit.Runtime) []string {
	h, ok := kit.As[settingsReader](rt)
	if !ok {
		return nil
	}
	v, err := h.Settings(ctx, cs.ScopeService, "")
	if err != nil {
		return nil
	}
	return cs.Strings(cs.Map(v.Values), cs.ChecksOff)
}

// IsOff reports whether findings of rule (a name without version) are left out because the user turned the check
// off (checks.off). The user decides, whatever the severity: "might not be serious to our user, who are we to decide?".
// The anti-hiding rule (design/ideas.profiles-packs-graph.md, seam 60) binds packs, defaults and automatic filters,
// never this explicit choice.
func IsOff(off []string, rule string) bool { return slices.Contains(off, rule) }
