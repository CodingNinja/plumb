package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"plumb.app/backend/internal/demo/world"
)

func findingID(fs []world.Finding, rule, p string) string {
	for i := range fs {
		if fs[i].Rule == rule && fs[i].SubjectPath == p {
			return fs[i].ID
		}
	}
	return ""
}

func nonEmpty(ids ...string) []string {
	var out []string
	for _, id := range ids {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

var numUnitRe = regexp.MustCompile(`\b\d+(?:\.\d+)? ?(?:Hz|ms|MB|kB|%)`)

// buildClaims derives claims for the claimValues, certaintyEscalation and premiseRefusal scenarios, the
// alignmentArea pairs (with their code evidence) and a few AI-extracted, unchecked claims.
func (rc *repoCtx) buildClaims(b *builder, fs []world.Finding) []world.Claim {
	var out []world.Claim
	mk := func(p string, line int, subject, predicate, object, epistemic, label, status, basis, reason, scenario string, ev []world.Evidence, fids []string) {
		dc := rc.byPath[p]
		if dc == nil {
			return
		}
		out = append(out, world.Claim{
			ID: "c_" + hashHex(12, rc.id, p, strconv.Itoa(line), subject, object), RepoID: rc.id, DocID: dc.d.ID, Line: line,
			Text: rc.lineText(dc, line), Subject: subject, Predicate: predicate, Object: object, Epistemic: epistemic, Label: label, Status: status,
			Basis: basis, Reason: reason, Scenario: scenario, Evidence: ev, FindingIDs: fids,
		})
	}
	file := func(text, p string, line int, basis string) world.Evidence {
		return world.Evidence{Text: text, Basis: basis, Weight: weightOf(basis), Kind: "file", Path: p, Line: line}
	}
	// claimValues: two docs disagree about the rate of CAN id 0x1F201.
	for _, c := range []struct{ p, val string }{{"docs/can/rates.md", "10 Hz"}, {"docs/bench/gateway-sampling.md", "20 Hz"}} {
		line := 7
		status, reason := world.ClaimUnsupport, "the other document gives a different rate and no source literal backs this one"
		ev := []world.Evidence{file("conflicts with the other doc ("+map[string]string{"docs/can/rates.md": "docs/bench/gateway-sampling.md", "docs/bench/gateway-sampling.md": "docs/can/rates.md"}[c.p]+")", c.p, line, world.BasisObserved)}
		fids := nonEmpty(findingID(fs, "consistency.claim_value_conflict@1", c.p), findingID(fs, "provenance.claim_lost_evidence@1", c.p))
		if c.p == "docs/can/rates.md" {
			status, reason = world.ClaimContradict, "verified once, but the literal 0x1F201 is gone from Sources/CanDecoder/EngineSpeedFrame.swift and the other doc says 20 Hz"
			ev = append(ev, world.Evidence{Text: "verified by Mara Lindqvist (a person read it); its literal dependency was later removed", Basis: world.BasisObserved, Weight: weightObserved, Kind: "ledger"})
		}
		mk(c.p, line, "CAN id 0x1F201", "is sent at", c.val, "asserted", "", status, world.BasisObserved, reason, "claimValues", ev, fids)
	}
	// certaintyEscalation and premiseRefusal: the "our binnacle is S12X" chain.
	refuted := "the owner states the binnacle's MCU is unknown and not S12X; a human recorded a refutation"
	refEv := []world.Evidence{
		{Text: "refutation recorded in the ledger (our binnacle · is · S12X)", Basis: world.BasisObserved, Weight: weightObserved, Kind: "ledger"},
		file("OWNER-STATED: the binnacle's MCU is unknown and not S12X", "reports/OWNER_NOTES.md", 0, world.BasisObserved),
	}
	mk("reports/CAPTURE_SUMMARY.md", 7, "our binnacle", "is", "S12X", "asserted", "", world.ClaimRefuted, world.BasisObserved, refuted, "certaintyEscalation", refEv,
		nonEmpty(findingID(fs, "provenance.certainty_escalation@1", "reports/CAPTURE_SUMMARY.md"), findingID(fs, "refusal.premise@1", "reports/CAPTURE_SUMMARY.md"), findingID(fs, "provenance.refuted_restated@1", "reports/CAPTURE_SUMMARY.md")))
	mk("reports/HELM_FLASH_PLAN.md", 5, "our binnacle", "is", "S12X", "asserted", "", world.ClaimRefuted, world.BasisObserved, refuted, "premiseRefusal", refEv,
		nonEmpty(findingID(fs, "provenance.refuted_restated@1", "reports/HELM_FLASH_PLAN.md")))
	mk("reports/FIRMWARE_INVENTORY.md", 49, "the uxdbwabr image", "is the nearest relative of", "our binnacle", "proxy", "INFERRED", world.ClaimSupported, world.BasisInferred,
		"hedged on purpose: the repo's INFERRED label marks it as a proxy, not an identity", "certaintyEscalation",
		[]world.Evidence{file("hedged origin of the later, unhedged claim", "reports/FIRMWARE_INVENTORY.md", 49, world.BasisInferred)}, nil)
	mk("reports/ENGINE_IDENTITY.md", 3, "our engine", "is", "ProjectId 41", "asserted", "READ", world.ClaimSupported, world.BasisObserved,
		"the capture matches the ProjectId 41 row byte for byte; it says nothing about the binnacle", "premiseRefusal",
		[]world.Evidence{file("captured key identical to the projlist row, 94 of 94 bytes", "reports/ENGINE_IDENTITY.md", 5, world.BasisObserved)}, nil)
	// alignmentArea: doc statements against code, with the code line as evidence.
	for _, e := range b.fx.exp.Alignment {
		kind, sym := str(e.Details, "kind"), str(e.Details, "symbol")
		docLine := intOf(e.Details["doc_line"])
		if e.Path == "" || docLine == 0 || kind == "code_only" || rc.byPath[e.Path] == nil {
			continue
		}
		cp, cl := str(e.Details, "code_path"), intOf(e.Details["code_line"])
		var ev []world.Evidence
		status, basis, reason := world.ClaimSupported, world.BasisObserved, "the code says the same ("+sym+")"
		switch kind {
		case "match":
			ev = append(ev, file(strings.TrimSpace(codeLine(rc, cp, cl)), cp, cl, world.BasisObserved))
		case "drifted":
			status = world.ClaimChanged
			reason = fmt.Sprintf("the doc says %s, the code says %s", str(e.Details, "doc_value"), str(e.Details, "code_value"))
			ev = append(ev, file(strings.TrimSpace(codeLine(rc, cp, cl)), cp, cl, world.BasisObserved))
		case "docs_only":
			status = world.ClaimUnsupport
			reason = sym + " was removed in " + shortHash(str(e.Details, "removed_in"))
			ev = append(ev, world.Evidence{Text: reason, Basis: world.BasisObserved, Weight: weightObserved, Kind: "commit", Commit: shortHash(str(e.Details, "removed_in"))})
		default:
			continue
		}
		mk(e.Path, docLine, sym, "is documented as", rc.lineText(rc.byPath[e.Path], docLine), "asserted", "", status, basis, reason, "alignmentArea", ev, nil)
	}
	// A few claims the on-device model extracted and nothing has checked yet.
	n := 0
	for _, dc := range rc.docs {
		if n >= 4 || dc.d.Demo || strings.HasPrefix(dc.raw.Path, "src/") || dc.raw.Path == "docs/can/rates.md" || dc.raw.Path == "docs/bench/gateway-sampling.md" {
			continue
		}
		for i, l := range dc.p.Lines {
			if m := numUnitRe.FindString(l); m != "" && !strings.HasPrefix(strings.TrimSpace(l), "#") {
				c := world.Claim{
					ID: "c_" + hashHex(12, rc.id, dc.raw.Path, strconv.Itoa(i+1), m), RepoID: rc.id, DocID: dc.d.ID, Line: i + 1, Text: strings.TrimSpace(l),
					Subject: strings.TrimSuffix(dc.d.Title, "."), Predicate: "states", Object: m, Epistemic: "asserted", Status: world.ClaimAIUnchk, Basis: world.BasisHypothesis,
					Reason: "extracted by the on-device model; no deterministic check has looked at it", Scenario: "demo:ai-extracted",
					Evidence: []world.Evidence{file("the sentence the claim was extracted from", dc.raw.Path, i+1, world.BasisHypothesis)},
					AI:       b.aiLine(fmt.Sprintf("%s reads as a measurable claim (%s) about %s.", path1(dc.raw.Path), m, dc.d.Title), dc.raw.Path+l, 90+n*17),
				}
				out = append(out, c)
				n++
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DocID != out[j].DocID {
			return out[i].DocID < out[j].DocID
		}
		return out[i].Line < out[j].Line
	})
	return out
}

func path1(p string) string {
	return p[strings.LastIndex(p, "/")+1:]
}

func intOf(v any) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

func codeLine(rc *repoCtx, p string, line int) string {
	lines := strings.Split(rc.src.corpus[p], "\n")
	if line >= 1 && line <= len(lines) {
		return lines[line-1]
	}
	return p
}
