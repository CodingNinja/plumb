package reader

import (
	"strings"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's systems (b2-24): hand-written so the Systems list and the System page show every element they have, in
// the telltale repository only (its documents and src/trim code are the demo world's). Documents are named by path
// and resolved against the world, so a document that opens in the reader is the world's own. Engine Trim has every
// section; Trim calibration is the sparse one (planned, one document, nothing scored).

type demoDoc struct {
	path, tier, reason string
}

type demoSystem struct {
	row       gen.SystemRow
	docs      []demoDoc
	source    string            // path of the source of truth; "" for none
	verified  bool              // a person verified the source of truth
	competing []string          // paths
	replaced  []string          // paths the source of truth replaces
	claims    []gen.SystemClaim // DocUID filled from Path
	code      []gen.SystemCode
	instr     []gen.SystemInstruction // DocUID filled from Path
	activity  []int64
	nonFacts  []gen.SystemNonFact
	changed7d int64
	valid     [2]int64 // valid, checked
	summary   string
}

const demoSystemsRepo = "telltale"

func demoSystems() []demoSystem {
	return []demoSystem{
		{
			row: gen.SystemRow{Key: "can-decoder", Title: "CAN decoder", TitleBasis: "path", Kind: "directory", Status: "implemented", Coverage: "documented",
				RootPaths: []string{"src/can"}, SourceFiles: 14, SourceLines: 3120, DerivationRule: "source-folder",
				DerivationReasons: []string{"src/can holds 14 source files", "8 documents link into src/can"}},
			docs: []demoDoc{
				{"docs/can-gateway.md", "direct", "Links into src/can"}, {"docs/can/frame-layout.md", "direct", "Lives beside the code it describes"},
				{"docs/can/rates.md", "direct", "Names files in src/can"}, {"docs/can/error-handling.md", "direct", "Names files in src/can"},
				{"docs/can-decoder-timeouts.md", "structural", "Shares headings with the system's documents"}, {"docs/can/bring-up-notes.md", "related", "Mentions the system by name"},
			},
			source: "docs/can-gateway.md", summary: "The CAN gateway reads frames from the boat's NMEA 2000 backbone, decodes the ones Telltale understands and drops the rest.",
			claims:   []gen.SystemClaim{{Path: "docs/can/rates.md", Text: "The decoder polls the bus every 50 ms.", State: "drifted", EvidencePath: "src/trim/trim_rate.h", EvidenceLine: 12}},
			code:     []gen.SystemCode{{Path: "src/trim/trim_control.cpp", Symbol: "decode_frame", Line: 88, Inbound: 6}},
			instr:    []gen.SystemInstruction{{Path: "AGENTS.md", Rules: 3}},
			activity: []int64{0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0}, valid: [2]int64{3, 5},
		},
		{
			row: gen.SystemRow{Key: "config", Title: "Config", TitleBasis: "path", Kind: "directory", Status: "implemented", Coverage: "thin",
				RootPaths: []string{"config"}, SourceFiles: 5, SourceLines: 410, DerivationRule: "source-folder",
				DerivationReasons: []string{"config holds 5 configuration files"}},
			docs:   []demoDoc{{"docs/reference/config-keys.md", "direct", "Names keys in config/telltale.yaml"}, {"SETUP.md", "direct", "Names files in config"}, {"docs/flashing.md", "related", "Mentions the system by name"}},
			source: "SETUP.md", competing: []string{"docs/reference/config-keys.md"}, valid: [2]int64{1, 3},
			summary:  "Setting up Telltale takes a Raspberry Pi, a CAN hat and the config file in config/telltale.yaml.",
			activity: []int64{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			row: gen.SystemRow{Key: "dashboard", Title: "Dashboard", TitleBasis: "manifest", Kind: "module", Status: "implemented", Coverage: "thin",
				RootPaths: []string{"web/dashboard"}, SourceFiles: 31, SourceLines: 5400, DerivationRule: "manifest",
				DerivationReasons: []string{"web/dashboard/package.json names the package \"dashboard\""}},
			docs:   []demoDoc{{"docs/dashboard.md", "direct", "Links into web/dashboard"}, {"docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md", "related", "Names the package"}},
			source: "docs/dashboard.md", verified: true, valid: [2]int64{1, 1},
			activity: []int64{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			row: gen.SystemRow{Key: "engine-trim", Title: "Engine Trim", TitleBasis: "manifest", Kind: "module", Status: "implemented", Coverage: "documented",
				RootPaths: []string{"src/trim", "Sources/EngineTrim"}, SourceFiles: 15, SourceLines: 2380, DerivationRule: "manifest",
				DerivationReasons: []string{"Package.swift names the target \"EngineTrim\" in Sources/EngineTrim", "src/trim holds 6 source files", "12 documents link into src/trim or Sources/EngineTrim"}},
			docs: []demoDoc{
				{"TRIM_CONTROL.md", "direct", "Links into src/trim"}, {"TRIM_ARCHITECTURE.md", "direct", "Links into Sources/EngineTrim"},
				{"TRIM.md", "direct", "Names files in src/trim"}, {"TRIM_PLAN_V2.md", "structural", "Shares headings with the system's documents"},
				{"docs/can-gateway.md", "related", "Mentions TrimController"}, {"docs/calibration-guide.md", "related", "Mentions the system by name"},
				{"CLAUDE.md", "related", "Agent instructions for this folder"},
			},
			source: "TRIM_CONTROL.md", verified: true, competing: []string{"TRIM_ARCHITECTURE.md"}, replaced: []string{"TRIM.md"},
			summary: "Engine Trim controls the outboard's trim position and exposes the trim state to the helm display. Position is broadcast on CAN at 10 Hz; calibration is proposed but not built.",
			claims: []gen.SystemClaim{
				{Path: "TRIM_CONTROL.md", Text: "The trim position is broadcast at 10 Hz.", State: "drifted", Anchor: "broadcast", Line: 41, EvidencePath: "src/trim/trim_rate.h", EvidenceLine: 9},
				{Path: "TRIM_CONTROL.md", Text: "The actuator gives up after 3 retries.", State: "contradicted", Anchor: "retries", Line: 63, EvidencePath: "Sources/EngineTrim/TrimActuator.swift", EvidenceLine: 27},
			},
			code: []gen.SystemCode{
				{Path: "Sources/EngineTrim/TrimGovernor.swift", Symbol: "TrimGovernor.tick()", Line: 34, Inbound: 9},
				{Path: "src/trim/trim_control.cpp", Symbol: "trim_control_step", Line: 52, Inbound: 7},
				{Path: "Sources/EngineTrim/TrimActuator.swift", Symbol: "TrimActuator.move(to:)", Line: 18, Inbound: 5},
				{Path: "Sources/EngineTrim/TrimSensorBus.swift", Symbol: "TrimSensorBus.read()", Line: 22, Inbound: 4},
			},
			instr:     []gen.SystemInstruction{{Path: "CLAUDE.md", Rules: 4}, {Path: "AGENTS.md", Rules: 3, Conflicts: true}},
			activity:  []int64{0, 1, 0, 0, 2, 0, 0, 1, 0, 3, 1, 0, 0, 2},
			nonFacts:  []gen.SystemNonFact{{Statement: "The trim sensor reads the hull angle", Correct: "It reads the drive's tilt angle, not the hull's.", Reason: "The sensor sits on the drive."}},
			changed7d: 2, valid: [2]int64{4, 6},
		},
		{
			row: gen.SystemRow{Key: "legacy-telemetry", Title: "Legacy telemetry", TitleBasis: "path", Kind: "directory", Status: "removed", Coverage: "missing",
				RootPaths: []string{"src/telemetry"}, SourceFiles: 0, SourceLines: 0, DerivationRule: "documents",
				DerivationReasons: []string{"4 documents describe src/telemetry, which is no longer in the repository"}},
			docs: []demoDoc{
				{"docs/legacy-telemetry/overview.md", "direct", "Describes src/telemetry"}, {"docs/legacy-telemetry/collector.md", "direct", "Describes src/telemetry"},
				{"docs/legacy-telemetry/retention.md", "direct", "Describes src/telemetry"}, {"docs/legacy-telemetry/wire-format.md", "direct", "Describes src/telemetry"},
			},
		},
		{
			row: gen.SystemRow{Key: "trim-calibration", Title: "Trim calibration", TitleBasis: "heading", Kind: "other", Status: "planned", Coverage: "missing",
				RootPaths: []string{"Sources/EngineTrim/Calibration"}, DerivationRule: "documents",
				DerivationReasons: []string{"A plan describes Sources/EngineTrim/Calibration, which has no code yet"}},
			docs: []demoDoc{{"docs/calibration-guide.md", "direct", "Describes Sources/EngineTrim/Calibration"}},
		},
	}
}

// demoSystemsOf returns the demo systems of repository r with every document resolved; nil for other repositories.
func (a *Area) demoSystemsOf(r *world.Repo) []demoSystem {
	if r.Name != demoSystemsRepo {
		return nil
	}
	return demoSystems()
}

// docAt is the world's live document of repository repoID at path, nil when there is none.
func (a *Area) docAt(repoID, p string) *world.Doc {
	for i := range a.w.Docs {
		if d := &a.w.Docs[i]; d.RepoID == repoID && d.Path == p && !d.Deleted {
			return d
		}
	}
	return nil
}

// systemFindings is how many open findings are about the system, and how many of those are High or Critical. It is
// the real service's rule: a finding counts when its subject is a member document or under one of the system's roots,
// whatever its severity, and open means what the Findings list shows as open with the checks the user turned off left
// out. The shell area serves that list; without it (the reader alone) the world's own states count.
func (a *Area) systemFindings(repoID string, s *demoSystem) (n, severe int64) {
	paths := map[string]bool{}
	for _, d := range s.docs {
		if a.docAt(repoID, d.path) != nil {
			paths[d.path] = true
		}
	}
	count := func(f host.OpenFinding) {
		if f.Path == "" || !(paths[f.Path] || underAny(s.row.RootPaths, f.Path)) {
			return
		}
		n++
		if f.Severity == world.SevCritical || f.Severity == world.SevHigh {
			severe++
		}
	}
	if src := a.h.FindingsSource(); src != nil {
		for _, f := range src.OpenFindings(repoID) {
			count(f)
		}
		return n, severe
	}
	for i := range a.w.Findings {
		if f := &a.w.Findings[i]; f.RepoID == repoID && (f.State == world.StateConfirmed || f.State == world.StateSuspected) {
			count(host.OpenFinding{Path: f.SubjectPath, Severity: f.Severity})
		}
	}
	return n, severe
}

func underAny(roots []string, p string) bool {
	for _, r := range roots {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// listRow is a demo system's list row with its facts.
func (a *Area) listRow(repoID string, s *demoSystem) gen.SystemRow {
	row := s.row
	row.RootPaths = append([]string{}, s.row.RootPaths...)
	row.DerivationReasons = append([]string{}, s.row.DerivationReasons...)
	row.OpenFindings, _ = a.systemFindings(repoID, s)
	row.Changed7d, row.SourceOfTruthState = s.changed7d, "none"
	for _, d := range s.docs {
		if a.docAt(repoID, d.path) != nil {
			row.Documents++
		}
	}
	if src := a.docAt(repoID, s.source); src != nil {
		row.SourceOfTruthDocUID, row.SourceOfTruthPath, row.Freshness = src.ID, src.Path, src.Freshness.Band
		row.Competing = int64(len(s.competing))
		switch {
		case len(s.competing) > 0:
			row.SourceOfTruthState = "competing"
		case s.verified:
			row.SourceOfTruthState = "verified"
		default:
			row.SourceOfTruthState = "inferred"
		}
	} else if row.Documents > 0 && row.Status != "planned" {
		row.Freshness = "exempt"
	}
	return row
}

// page is a demo system's page.
func (a *Area) page(repoID string, s *demoSystem, asOf time.Time) *gen.SystemsGetResult {
	out := &gen.SystemsGetResult{System: a.listRow(repoID, s), Documents: []gen.SystemDocument{}, Decisions: []gen.KnowledgeRef{}, Ideas: []gen.KnowledgeRef{}, ValidDocuments: s.valid[0], CheckedDocuments: s.valid[1]}
	for _, d := range demoDecisions() {
		if d.row.Subsystem == s.row.Key {
			out.Decisions = append(out.Decisions, gen.KnowledgeRef{Key: d.row.Key, Title: d.row.Title, Status: d.row.Status})
		}
	}
	for _, i := range demoIdeas() {
		if i.row.Subsystem == s.row.Key {
			out.Ideas = append(out.Ideas, gen.KnowledgeRef{Key: i.row.Key, Title: i.row.Title, Status: i.row.Status})
		}
	}
	var newest time.Time
	for _, m := range s.docs {
		d := a.docAt(repoID, m.path)
		if d == nil {
			continue
		}
		out.Documents = append(out.Documents, gen.SystemDocument{DocUID: d.ID, Path: d.Path, Tier: m.tier, Reason: m.reason, Intent: d.Intent.Value,
			Freshness: d.Freshness.Band, Validity: d.Validity.State, Lifecycle: d.Lifecycle.Final})
		if d.LastChange.At.After(newest) && !d.LastChange.At.After(asOf) {
			newest = d.LastChange.At
		}
		if len(out.Recent) < recentDemo {
			out.Recent = append(out.Recent, gen.SystemChange{At: d.LastChange.At.UTC(), DocUID: d.ID, Path: d.Path, Commit: shortHash(d.LastChange.Commit)})
		}
	}
	sortRecent(out.Recent)
	out.LastDocChangeAt = newest.UTC()
	source := func(p string) (gen.SystemSource, bool) {
		d := a.docAt(repoID, p)
		if d == nil {
			return gen.SystemSource{}, false
		}
		return gen.SystemSource{DocUID: d.ID, Path: d.Path, Basis: "inferred", Freshness: d.Freshness.Band}, true
	}
	if src, ok := source(s.source); ok {
		if s.verified {
			src.Basis, src.VerifiedAt, src.VerifiedCommit = "observed", asOf.Add(-25*24*time.Hour).UTC(), "a83f21d"
		}
		src.Supersedes = append([]string{}, s.replaced...)
		out.SourceOfTruth = &src
		if s.summary != "" {
			out.Summary = &gen.SystemSummary{Text: s.summary, DocUID: src.DocUID, Path: src.Path}
		}
	}
	for _, p := range s.competing {
		if c, ok := source(p); ok {
			out.Competing = append(out.Competing, c)
		}
	}
	for _, c := range s.claims {
		if d := a.docAt(repoID, c.Path); d != nil {
			c.DocUID = d.ID
			out.ClaimsAtRisk = append(out.ClaimsAtRisk, c)
		}
	}
	out.Code = append(out.Code, s.code...)
	for _, in := range s.instr {
		if d := a.docAt(repoID, in.Path); d != nil {
			in.DocUID = d.ID
			out.Instructions = append(out.Instructions, in)
		}
	}
	if len(s.activity) > 0 {
		out.Activity, out.ActivityThrough = append([]int64{}, s.activity...), asOf.UTC()
	}
	out.NonFacts = append(out.NonFacts, s.nonFacts...)
	for i := range out.NonFacts {
		out.NonFacts[i].At = asOf.Add(-14 * 24 * time.Hour).UTC()
	}
	_, severe := a.systemFindings(repoID, s)
	out.Capsule = demoCapsule(out, severe, asOf)
	return out
}

const recentDemo = 10

func sortRecent(r []gen.SystemChange) {
	for i := 1; i < len(r); i++ {
		for j := i; j > 0 && r[j].At.After(r[j-1].At); j-- {
			r[j], r[j-1] = r[j-1], r[j]
		}
	}
}

// demoCapsule builds the capsule the way the capsule engine does, from the page's own facts.
func demoCapsule(p *gen.SystemsGetResult, openHigh int64, asOf time.Time) *gen.SystemCapsule {
	in := capsule.Inputs{Identity: capsule.Identity{Name: p.System.Key, Roots: p.System.RootPaths, Status: p.System.Status, Docs: int(p.System.Documents),
		Files: int(p.System.SourceFiles), Snapshot: "main a83f21d", AsOf: asOf.UTC().Format("2006-01-02T15:04Z"), OpenHigh: int(openHigh)}}
	if s := p.SourceOfTruth; s != nil {
		in.Sources = append(in.Sources, capsule.SourceDoc{Path: s.Path, Band: s.Freshness, Basis: s.Basis})
	}
	for _, d := range p.Decisions {
		if d.Status == "accepted" || d.Status == "rejected" || d.Status == "deferred" {
			in.Decisions = append(in.Decisions, capsule.Decision{Title: d.Title, Status: d.Status})
		}
	}
	for _, c := range p.Code {
		in.EntryPoints = append(in.EntryPoints, capsule.EntryPoint{Name: c.Symbol, Path: c.Path, Line: int(c.Line), Inbound: int(c.Inbound)})
	}
	for _, i := range p.Ideas {
		if i.Status == "open_question" || i.Status == "deferred" {
			in.Questions = append(in.Questions, capsule.Question{Text: i.Title, Basis: "observed"})
		}
	}
	for _, n := range p.NonFacts {
		in.Refutations = append(in.Refutations, capsule.Refutation{Subject: n.Statement, Reason: n.Reason, Correct: n.Correct, Actor: "you", Date: n.At.Format("2006-01-02")})
	}
	for _, r := range p.Recent {
		in.RecentChanges = append(in.RecentChanges, capsule.Change{Ref: r.Commit, Date: r.At.Format("2006-01-02"), Path: r.Path})
	}
	c := capsule.Build(&in, capsule.DefaultBudget)
	return &gen.SystemCapsule{Markdown: c.Markdown, TokenEstimate: int64(c.TokenEstimate), BuiltAt: asOf.Add(-2 * time.Minute).UTC()}
}
