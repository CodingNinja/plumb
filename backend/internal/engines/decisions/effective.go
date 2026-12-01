package decisions

import (
	"cmp"
	"slices"
)

// Row is one decision as the status and effective-basis steps see it.
type Row struct {
	Key          string
	Status       string
	Basis        string
	SupersededBy string
}

// Registration is one accepted registration of the ledger (a human accepted an agent's register_decision).
type Registration struct {
	Key    string
	Status string
	AtMs   int64
}

// Effective is one decision_effective row.
type Effective struct {
	Key        string
	Basis      string
	Status     string
	AcceptedMs int64
}

var statuses = map[string]bool{
	"proposed": true, "accepted": true, "rejected": true, "deferred": true, "superseded": true, "reverted": true, "unknown": true,
}

// ApplySupersession returns rows with the status superseded for every decision whose SupersededBy names a decision
// that exists in rows (a decision superseded by something we cannot see keeps its status, since the evidence of the
// supersession is missing). The input is not changed.
func ApplySupersession(rows []Row) []Row {
	have := make(map[string]bool, len(rows))
	for i := range rows {
		have[rows[i].Key] = true
	}
	out := slices.Clone(rows)
	for i := range out {
		r := &out[i]
		if r.SupersededBy != "" && r.SupersededBy != r.Key && have[r.SupersededBy] &&
			r.Status != "rejected" && r.Status != "reverted" {
			r.Status = "superseded"
		}
	}
	return out
}

// EffectiveRows returns one effective row per decision key of rows (ordered by key). A decision that a human
// accepted a registration for, and whose L1 basis is attested (an agent's registration), becomes judged with the
// accepted status; every other decision keeps its basis and status. Only human-accepted registrations arrive here
// (the ledger view's Human rows): an agent's own registration changes nothing. An accepted status that is not a
// decision status is ignored. With several registrations of one key the latest wins.
func EffectiveRows(rows []Row, regs []Registration) []Effective {
	latest := map[string]Registration{}
	for _, r := range regs {
		if !statuses[r.Status] {
			continue
		}
		if cur, ok := latest[r.Key]; !ok || r.AtMs >= cur.AtMs {
			latest[r.Key] = r
		}
	}
	seen := map[string]bool{}
	var out []Effective
	for _, r := range rows {
		if seen[r.Key] {
			continue
		}
		seen[r.Key] = true
		e := Effective{Key: r.Key, Basis: r.Basis, Status: r.Status}
		if reg, ok := latest[r.Key]; ok && r.Basis == "attested" {
			e.Basis, e.Status, e.AcceptedMs = "judged", reg.Status, reg.AtMs
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Effective) int { return cmp.Compare(a.Key, b.Key) })
	return out
}
