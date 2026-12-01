package derive_test

import (
	"bytes"
	"encoding/json/jsontext"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/freshness"
)

// The freshness goldens live with the pure engine (engines/freshness/testdata); the engine package may not touch
// the file system (enginepurity), so this test, which may, compares and rewrites them.
var updateFreshness = flag.Bool("update", false, "rewrite engines/freshness/testdata/*.golden.json")

const freshnessTestdata = "../../engines/freshness/testdata"

// Times of the goldens, Unix ms UTC.
const (
	msDay           = int64(freshness.MsPerDay)
	workedAsOf      = int64(1_794_528_000_000) // 2026-11-13: the worked example's "21 days ago" is 2026-10-23
	fixtureAsOf     = int64(1_793_491_200_000) // 2026-11-01: as_of of every fixture profile
	workedCommitOID = "a83f21d0c4e1b2a3f4d5e6f708192a3b4c5d6e7f"
)

func oidOf(prefix string) string { return (prefix + strings.Repeat("0", 40))[:40] }

func dep(kind freshness.DepKind, id string, tier engine.Tier) freshness.Dependency {
	label := id
	if kind == freshness.DepSymbol {
		label = id[strings.LastIndex(id, ":")+1:] + "()"
	}
	return freshness.Dependency{Kind: kind, ID: id, Label: label, Tier: tier}
}

func fileAt(id string, tier engine.Tier, added, deleted, atBaseline int) freshness.Dependency {
	d := dep(freshness.DepFile, id, tier)
	d.File = freshness.FileChange{Added: added, Deleted: deleted, BaselineLines: atBaseline}
	return d
}

// goneDep is a missing direct dependency.
func goneDep(kind freshness.DepKind, id string) freshness.Dependency {
	d := dep(kind, id, engine.Direct)
	d.Missing = true
	return d
}

// workedExample is §10.6's docs/architecture/CAN.md as a hand-built input: 8 direct files (6 with δ = 1.0, 2 with
// δ = 0), 3 structural files (2 with δ = 0.5, 1 with δ = 0), two missing direct references, one broken link,
// PROTOCOL_REFERENCE.md with 40% of its sections changed, baseline the last change a83f21d 21 days before as_of.
func workedExample() freshness.Input {
	controller := fileAt("src/engine_controller.cpp", engine.Direct, 212, 98, 400)
	controller.EvidenceIDs = []int64{1183, 1182}
	parse := goneDep(freshness.DepSymbol, "src/can/packet.cpp::parse_packet_v1")
	parse.EvidenceIDs = []int64{1190}
	gateway := goneDep(freshness.DepFile, "src/legacy/gateway.cpp")
	gateway.EvidenceIDs = []int64{1191}
	return freshness.Input{
		Doc: "doc-can", Path: "docs/architecture/CAN.md", Intent: "architecture", Lifecycle: "active", AsOf: workedAsOf,
		Baseline: freshness.Baseline{Kind: freshness.BaselineLastChange, Commit: workedCommitOID, AtMs: workedAsOf - 21*msDay, HasTime: true},
		Dependencies: []freshness.Dependency{
			controller,
			fileAt("src/trim_actuator.cpp", engine.Direct, 90, 40, 300),
			fileAt("src/trim_limits.cpp", engine.Direct, 30, 10, 80),
			fileAt("src/trim_sensor.cpp", engine.Direct, 25, 5, 60),
			fileAt("src/trim_state.cpp", engine.Direct, 60, 20, 120),
			fileAt("src/trim_tab.cpp", engine.Direct, 22, 0, 40),
			fileAt("src/can_bus.cpp", engine.Direct, 0, 0, 200),
			fileAt("src/config.cpp", engine.Direct, 0, 0, 50),
			fileAt("src/protocol/frames.h", engine.Structural, 6, 4, 30),
			fileAt("src/protocol/ids.h", engine.Structural, 8, 2, 40),
			fileAt("src/util/log.cpp", engine.Structural, 0, 0, 90),
			parse, gateway,
		},
		Links: 14, BrokenLinks: 1,
		Linked:   []freshness.LinkedDoc{{Path: "PROTOCOL_REFERENCE.md", SectionsChanged: 4, SectionsTotal: 10}},
		Validity: &freshness.Validity{State: "evidence_broken", Reason: "2 missing direct references"},
	}
}

// telltaleDocs are ten documents of the telltale fixture (fixtures/entropy-small/telltale), chosen across intents
// and the engine's branches, as hand-built inputs at the fixture's as_of. Each golden is reviewed in
// handoffs/m4-15.md; a formula change shows up as a diff of these files.
func telltaleDocs() map[string]freshness.Input {
	last := func(daysAgo int64, prefix string) freshness.Baseline {
		return freshness.Baseline{Kind: freshness.BaselineLastChange, Commit: oidOf(prefix), AtMs: fixtureAsOf - daysAgo*msDay, HasTime: true}
	}
	at := func(daysAgo int64) int64 { return fixtureAsOf - daysAgo*msDay }
	spec := goneDep(freshness.DepFile, "?/spec")
	spec.Label = "spec"
	spec.Ref = &engine.Evidence{Kind: engine.EvidencePathMention, Path: "CLAUDE.md", StartLine: 13, EndLine: 13, Excerpt: "Tests live in /spec"}
	sig := dep(freshness.DepSymbol, "src/can/packet_codec.cpp::decode_frame", engine.Direct)
	sig.Symbol = freshness.SymbolSignature
	body := dep(freshness.DepSymbol, "src/can/packet_codec.cpp::encode_frame", engine.Direct)
	body.Symbol = freshness.SymbolBody
	unextracted := dep(freshness.DepSymbol, "src/trim/trim_control.cpp::apply_trim", engine.Direct)
	unextracted.Symbol, unextracted.File = freshness.SymbolUnextracted, freshness.FileChange{Added: 12, Deleted: 3, BaselineLines: 180}
	lockFile := dep(freshness.DepFile, "package.json", engine.Direct)
	lockFile.Lockfile = true
	lockFact := dep(freshness.DepFact, "node.version", engine.Direct)
	lockFact.Lockfile, lockFact.ValueChanged = true, true
	lockSym := dep(freshness.DepSymbol, "tools/setup.sh::install", engine.Direct)
	lockSym.Lockfile = true
	partial := dep(freshness.DepFile, "src/ledger/store.cpp", engine.Direct)
	partial.File = freshness.FileChange{Unsized: true, PartialClone: true}
	return map[string]freshness.Input{
		// agentInstructions: CLAUDE.md says tests live in /spec, which moved to test/ (stale, the expected
		// staleness.freshness@4 finding; the findings engine adds +1 for an instruction file).
		"claude_md": {
			Doc: "doc-claude", Path: "CLAUDE.md", Intent: "agent_instructions", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline: last(60, "c1a0de"),
			Dependencies: []freshness.Dependency{
				spec,
				goneDep(freshness.DepFile, "?scripts/test.sh"),
				fileAt("package.json", engine.Direct, 30, 12, 40),
				fileAt("Makefile", engine.Direct, 25, 10, 60),
				fileAt("test", engine.Structural, 10, 0, 0),
			},
			Links: 6,
		},
		// readme: little moved in 30 days: fresh.
		"readme": {
			Doc: "doc-readme", Path: "README.md", Intent: "readme", Lifecycle: "active", AsOf: fixtureAsOf, Baseline: last(30, "7e4d3e"),
			Dependencies: []freshness.Dependency{
				fileAt("SETUP.md", engine.Direct, 0, 0, 80),
				fileAt("Package.swift", engine.Direct, 2, 2, 40),
				fileAt("src/trim", engine.Structural, 0, 0, 0),
			},
			Links: 12,
		},
		// architecture: two of five direct files rewritten, one deleted, a broken anchor, a linked doc 40% changed:
		// drifting.
		"trim_architecture": {
			Doc: "doc-trim-arch", Path: "TRIM_ARCHITECTURE.md", Intent: "architecture", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline: last(75, "a2c4e6"),
			Dependencies: []freshness.Dependency{
				fileAt("src/trim/trim_control.cpp", engine.Direct, 140, 60, 300),
				fileAt("src/trim/trim_control.h", engine.Direct, 30, 12, 60),
				fileAt("src/trim/trim_limits.h", engine.Direct, 2, 1, 40),
				fileAt("src/trim/trim_rate.h", engine.Direct, 0, 0, 30),
				fileAt("src/trim/trim_tables.generated.h", engine.Direct, 0, 0, 900),
				fileAt("src/can", engine.Structural, 8, 4, 0),
				fileAt("docs/can", engine.Structural, 0, 0, 0),
				goneDep(freshness.DepFile, "src/trim/trim_pid.cpp"),
			},
			Links: 9, BrokenAnchors: 1,
			Linked: []freshness.LinkedDoc{{Path: "TRIM_CONTROL.md", SectionsChanged: 2, SectionsTotal: 5}, {Path: "TRIM.md", SectionsChanged: 0, SectionsTotal: 4}},
		},
		// guide_setup: a human verified it at the Mac 10 days ago; its lockfile says the Node version changed.
		"setup": {
			Doc: "doc-setup", Path: "SETUP.md", Intent: "guide_setup", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline:      freshness.Baseline{Kind: freshness.BaselineVerification, Commit: oidOf("5e7a90"), AtMs: at(10), HasTime: true},
			Dependencies:  []freshness.Dependency{lockFile, lockFact, lockSym, fileAt("pnpm-lock.yaml", engine.Direct, 40, 38, 900)},
			Links:         5,
			NotConsidered: []string{"1 lockfile literal entry (validity checks it)"},
			Validity:      &freshness.Validity{State: "drifted", Reason: "1 lockfile entry no longer matches"},
		},
		// plan, completed: old but nothing moved, so age costs at most 6 points.
		"implementation_plan": {
			Doc: "doc-plan", Path: "IMPLEMENTATION_PLAN.md", Intent: "plan", Lifecycle: "completed", AsOf: fixtureAsOf,
			Baseline: last(200, "91a2b3"),
			Dependencies: []freshness.Dependency{
				fileAt("src/trim/trim_control.cpp", engine.Direct, 0, 0, 300),
				fileAt("Tests", engine.Structural, 0, 0, 0),
			},
			Links: 4,
		},
		// session_notes: exempt by intent.
		"session_summary_packet_parsing": {
			Doc: "doc-session", Path: "SESSION_SUMMARY_PACKET_PARSING.md", Intent: "session_notes", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline:     last(120, "5e5510"),
			Dependencies: []freshness.Dependency{fileAt("src/can/packet_codec.cpp", engine.Direct, 80, 30, 120)},
			Links:        3,
		},
		// investigation: one linked doc superseded, one with half its sections changed.
		"gateway_analysis": {
			Doc: "doc-gateway", Path: "GATEWAY_ANALYSIS.md", Intent: "investigation", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline: last(45, "6a7e3a"),
			Dependencies: []freshness.Dependency{
				fileAt("src/can/packet_codec.cpp", engine.Direct, 18, 6, 120),
				fileAt("config", engine.Structural, 3, 1, 0),
			},
			Links: 7,
			Linked: []freshness.LinkedDoc{
				{Path: "design/gateway-flow.md", Superseded: true},
				{Path: "docs/can-gateway.md", SectionsChanged: 3, SectionsTotal: 6},
			},
		},
		// decision with no dependencies and no links: unknown.
		"adr_0004": {
			Doc: "doc-adr4", Path: "docs/decisions/0004-store-trip-logs-in-sqlite.md", Intent: "decision", Lifecycle: "active",
			AsOf: fixtureAsOf, Baseline: last(300, "0d4a11"),
		},
		// api_reference: symbol drift (signature, body, and a baseline never extracted that falls back to file drift).
		"reference_api": {
			Doc: "doc-api", Path: "docs/reference/api.md", Intent: "api_reference", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline: last(90, "a91e0f"), Dependencies: []freshness.Dependency{
				sig, body, unextracted,
				fileAt("api/openapi.yaml", engine.Direct, 96, 40, 400),
			},
			Links: 8, BrokenLinks: 1,
		},
		// specification: the last change is dated 45 days after as_of (clock skew): it and two more future-dated
		// changes are ignored for P_age, which measures from the newest change that is not; a partial clone gives
		// a changed file drift 0.5 with its size unknown.
		"ledger_design": {
			Doc: "doc-ledger", Path: "LEDGER_DESIGN.md", Intent: "specification", Lifecycle: "active", AsOf: fixtureAsOf,
			Baseline:         freshness.Baseline{Kind: freshness.BaselineLastChange, Commit: oidOf("74d3a8"), AtMs: fixtureAsOf + 45*msDay, HasTime: true},
			EarlierChangesMs: []int64{fixtureAsOf + 400*msDay, fixtureAsOf + 3*msDay, fixtureAsOf + 2*3_600_000, at(103)},
			Dependencies: []freshness.Dependency{
				partial,
				fileAt("src/ledger/schema.sql", engine.Direct, 4, 2, 200),
			},
			Links: 2,
		},
	}
}

// checkGolden compares the indented explanation with testdata/<name>.golden.json, or rewrites it with -update.
func checkGolden(t *testing.T, name string, explanation []byte) {
	t.Helper()
	v := jsontext.Value(bytes.Clone(explanation))
	if err := v.Indent(jsontext.WithIndent("  ")); err != nil {
		t.Fatalf("indent: %v", err)
	}
	got := append([]byte(v), '\n')
	path := filepath.Join(freshnessTestdata, name+".golden.json")
	if *updateFreshness {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := fs.ReadFile(os.DirFS(freshnessTestdata), name+".golden.json")
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden:\n got: %s\nwant: %s", path, got, want)
	}
}

func TestFreshnessWorkedExampleGolden(t *testing.T) {
	in := workedExample()
	res, err := freshness.Score(&in)
	if err != nil {
		t.Fatalf("Score: %v", err)
	}
	if res.Score == nil || *res.Score != 36 || res.Band != freshness.BandStale {
		t.Fatalf("score %v band %s, want 36 stale", res.Score, res.Band)
	}
	if res.AgeDays != 21 || res.Candidate == nil {
		t.Errorf("age %v candidate %v", res.AgeDays, res.Candidate)
	}
	checkGolden(t, "worked_example", res.Explanation)
	// Byte for byte: the stored explanation is the compact form of the golden.
	if !*updateFreshness {
		want, err := fs.ReadFile(os.DirFS(freshnessTestdata), "worked_example.golden.json")
		if err != nil {
			t.Fatal(err)
		}
		compact := jsontext.Value(bytes.TrimSpace(want))
		if err := compact.Compact(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(compact, res.Explanation) {
			t.Errorf("explanation bytes:\n got: %s\nwant: %s", res.Explanation, compact)
		}
	}
}

func TestFreshnessTelltaleGoldens(t *testing.T) {
	docs := telltaleDocs()
	if len(docs) != 10 {
		t.Fatalf("%d golden docs, want 10", len(docs))
	}
	wantBand := map[string]freshness.Band{
		"claude_md": freshness.BandStale, "readme": freshness.BandFresh, "trim_architecture": freshness.BandDrifting,
		"setup": freshness.BandFresh, "implementation_plan": freshness.BandFresh,
		"session_summary_packet_parsing": freshness.BandExempt, "gateway_analysis": freshness.BandFresh,
		"adr_0004": freshness.BandUnknown, "reference_api": freshness.BandDrifting, "ledger_design": freshness.BandFresh,
	}
	for name, in := range docs {
		t.Run(name, func(t *testing.T) {
			res, err := freshness.Score(&in)
			if err != nil {
				t.Fatalf("Score: %v", err)
			}
			if res.Band != wantBand[name] {
				t.Errorf("band %s, want %s", res.Band, wantBand[name])
			}
			checkGolden(t, "telltale/"+name, res.Explanation)
		})
	}
	ledger := docs["ledger_design"]
	if res, err := freshness.Score(&ledger); err != nil || res.FutureCommits != 3 || res.AgeDays != 0 {
		t.Errorf("ledger_design: future %d age %v err %v, want 3 flagged and t clamped to 0", res.FutureCommits, res.AgeDays, err)
	}
}
