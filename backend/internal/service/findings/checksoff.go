package findings

import (
	"context"

	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/rules"
	"plumb.app/backend/internal/store"
)

// checksOff reads checks.off from the service settings: the rule names the user turned off in Settings > Checks
// (the one reader is rules.ChecksOff, shared with the Systems counts).
func checksOff(ctx context.Context, rt kit.Runtime) []string { return rules.ChecksOff(ctx, rt) }

// turnedOff reports whether the finding's check is turned off, whatever its severity. Such a finding is not raised:
// lists and counts leave it out, and its state is "suppressed" wherever it is looked up by id.
func (v *view) turnedOff(rec *store.FindingRecord) bool {
	return rules.IsOff(v.off, rec.Rule.Name())
}
