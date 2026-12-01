// Package privacy serves the Settings › Privacy and Settings › Advanced ops: privacy.egress (what left this Mac),
// privacy.deleteActivity, service.info and service.reset. The daemon implements Host.
package privacy

import (
	"context"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// Host is what the runtime serves for these ops. A runtime without it answers unavailable.
type Host interface {
	// Egress lists what was sent from this Mac in the last days days (newest first) and the bytes of the last 7 days.
	Egress(ctx context.Context, days int) (bytesWeek int64, entries []gen.EgressEntry, err error)
	// DeleteActivity deletes the record of what Plumb and agents did and returns how many records went.
	DeleteActivity(ctx context.Context) (int64, error)
	// ServiceInfo says where the data is, how big it is and which version runs (Meta is filled by the op).
	ServiceInfo(ctx context.Context) (gen.ServiceInfoResult, error)
	// ServiceReset stops watching, closes the index, moves the old index to a backup and returns what was removed.
	ServiceReset(ctx context.Context, alsoJudgments bool) ([]gen.ServiceResetKind, error)
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodPrivacyEgress, egressOp),
		op(gen.MethodPrivacyDeleteActivity, deleteActivityOp),
		op(gen.MethodServiceInfo, infoOp),
		op(gen.MethodServiceReset, resetOp),
	}
}

func host(rt kit.Runtime) (Host, error) {
	h, ok := kit.As[Host](rt)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "this is not served here", false, nil)
	}
	return h, nil
}

func meta(now time.Time) gen.ResultMeta {
	return gen.ResultMeta{SnapshotID: "privacy@" + now.UTC().Format(time.RFC3339), IndexedAt: now.UTC()}
}

func egressOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.PrivacyEgressParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	days := int(p.Days)
	if days == 0 {
		days = 7
	}
	week, entries, err := h.Egress(ctx, days)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []gen.EgressEntry{}
	}
	return &gen.PrivacyEgressResult{BytesSentWeek: week, Entries: entries, Meta: meta(call.Runtime.Clock().Now())}, nil
}

func deleteActivityOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.PrivacyDeleteActivityParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	n, err := h.DeleteActivity(ctx)
	if err != nil {
		return nil, err
	}
	return &gen.PrivacyDeleteActivityResult{DeletedRows: n}, nil
}

func infoOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ServiceInfoParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	out, err := h.ServiceInfo(ctx)
	if err != nil {
		return nil, err
	}
	out.Meta = meta(call.Runtime.Clock().Now())
	return &out, nil
}

func resetOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ServiceResetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	removed, err := h.ServiceReset(ctx, p.AlsoDeleteJudgments)
	if err != nil {
		return nil, err
	}
	if removed == nil {
		removed = []gen.ServiceResetKind{}
	}
	return &gen.ServiceResetResult{Removed: removed, RestartNeeded: true}, nil
}
