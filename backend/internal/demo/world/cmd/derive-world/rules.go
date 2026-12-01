package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// Rules.sourceOfTruthMinA and Rules.sourceOfTruthMinGap (APP_DESIGN 4.12 and 10.7). The world restates them as
// the thresholds of its own simple authority rule; they are not the engine's constants.
const (
	sourceOfTruthMinA   = 60
	sourceOfTruthMinGap = 15
)

// hashHex is the first n hex characters of sha256 over the parts joined with NUL.
func hashHex(n int, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:n]
}

func repoID(name string) string { return "r_" + hashHex(12, "plumb-demo", name) }

// docID is a content hash of the repo id and the doc's first path, never a row id (seam S8).
func docID(repo, firstPath string) string { return "d_" + hashHex(12, repo, firstPath) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// clusters are the planted groups of expectations.json that drive authority and lifecycle.
type clusters struct {
	familyCanonical map[string]string // member -> canonical (version_family)
	contested       map[string]bool
	island          map[string]bool
	burst           map[string]bool
	nearDup         map[string]bool
}

func newClusters(exp *expFile) clusters {
	c := clusters{familyCanonical: map[string]string{}, contested: map[string]bool{}, island: map[string]bool{}, burst: map[string]bool{}, nearDup: map[string]bool{}}
	for _, cl := range exp.Clusters {
		for _, m := range cl.Members {
			switch cl.Kind {
			case "version_family":
				c.familyCanonical[m] = cl.Canonical
			case "contested":
				c.contested[m] = true
			case "island":
				c.island[m] = true
			case "doc_burst":
				c.burst[m] = true
			case "near_duplicate":
				c.nearDup[m] = true
			}
		}
	}
	return c
}

// intentFor classifies a doc by frontmatter, then path, then structure; anything else is an AI hypothesis.
func intentFor(p string, pd *parsedDoc, cl clusters) world.Basis {
	base := path.Base(p)
	if v := pd.Frontmatter["type"]; v != "" {
		return world.Basis{Value: v, Basis: "frontmatter", Confidence: 1, Reason: "frontmatter type: " + v}
	}
	pathRule := func(intent, why string) world.Basis {
		return world.Basis{Value: intent, Basis: "path", Confidence: 0.9, Reason: why}
	}
	switch {
	case base == "CLAUDE.md" || base == "AGENTS.md" || strings.HasSuffix(p, ".mdc"):
		return pathRule("agent_instructions", "agent instruction file name")
	case strings.HasPrefix(strings.ToLower(base), "readme"):
		return pathRule("readme", "README file name")
	case strings.HasPrefix(p, "docs/decisions/"):
		return pathRule("decision", "inside an ADR directory")
	case cl.burst[p]:
		return pathRule("session_notes", "root-level session artifact written in a burst by an agent")
	case strings.HasPrefix(p, "docs/meetings/"):
		return pathRule("meeting_notes", "inside docs/meetings")
	case strings.HasPrefix(p, "docs/investigations/"):
		return pathRule("investigation", "inside docs/investigations")
	case strings.HasPrefix(p, "docs/design-notes/") || strings.HasPrefix(p, "design/"):
		return pathRule("design_proposal", "inside a design directory")
	case strings.HasPrefix(p, "docs/runbooks/") || strings.HasPrefix(p, "docs/guides/"):
		return pathRule("guide_setup", "inside a guide directory")
	case strings.HasPrefix(p, "docs/reference/"):
		return pathRule("api_reference", "inside docs/reference")
	case strings.HasPrefix(p, "reports/"):
		return pathRule("research", "inside reports")
	case strings.Contains(strings.ToLower(base), "changelog"):
		return pathRule("changelog", "changelog file name")
	case strings.Contains(strings.ToLower(base), "plan"):
		return pathRule("plan", "plan in the file name")
	case strings.Contains(strings.ToLower(base), "architecture"):
		return pathRule("architecture", "architecture in the file name")
	case strings.HasPrefix(p, "docs/notes/") || strings.HasPrefix(p, "docs/field-notes/"):
		return pathRule("session_notes", "inside a notes directory")
	}
	if pd.Tasks.Total >= 3 {
		return world.Basis{Value: "todo", Basis: "structure", Confidence: 0.8, Reason: fmt.Sprintf("%d task list items", pd.Tasks.Total)}
	}
	if strings.Contains(strings.ToLower(pd.Title), "setup") || strings.Contains(strings.ToLower(pd.Title), "guide") || strings.Contains(strings.ToLower(pd.Title), "flash") {
		return world.Basis{Value: "guide_setup", Basis: "structure", Confidence: 0.7, Reason: "the title names a guide"}
	}
	return world.Basis{Value: "other", Basis: "ai_hypothesis", Confidence: 0.55, Reason: "no path or structure rule matched; the on-device model suggested other"}
}

var halfLife = map[string]float64{
	"policy": 1440, "specification": 720, "decision": 720, "architecture": 180, "guide_setup": 120, "readme": 180,
	"api_reference": 90, "investigation": 60, "plan": 45, "session_notes": 14, "other": 180,
}

func halfLifeFor(intent string) float64 {
	if h, ok := halfLife[intent]; ok {
		return h
	}
	return 180
}

// freshnessInput is what the freshness rule needs about one doc.
type freshnessInput struct {
	intent        string
	lifecycle     string
	baseline      time.Time
	baselineKind  string
	asOf          time.Time
	directChurn   []float64 // drift of each direct dependency in [0,1]
	missingDirect int
	missingStruct int
	brokenLinks   int
	brokenAnchors int
	related       int
	hasLinks      bool
	exempt        string // non-empty: why the doc is exempt
}

// computeFreshness applies APP_DESIGN 10.6 to the inputs. Every contribution is a penalty in points and
// Score = clamp(round(100 - sum)).
func computeFreshness(in *freshnessInput) world.Freshness {
	f := world.Freshness{Rule: "freshness@4", Basis: world.BasisInferred, BaselineKind: in.baselineKind, Contributions: []world.Signal{}}
	f.BaselineAt = in.baseline.Format("2006-01-02")
	f.AgeDays = int(in.asOf.Sub(in.baseline).Hours() / 24)
	if in.exempt != "" {
		f.Band, f.Reason, f.Basis = world.BandExempt, in.exempt, world.BasisObserved
		return f
	}
	if len(in.directChurn) == 0 && in.missingDirect == 0 && in.missingStruct == 0 && !in.hasLinks {
		f.Band, f.Reason = world.BandUnknown, "no referenced files or symbols and no links, so nothing to measure drift against"
		return f
	}
	var churn float64
	for _, d := range in.directChurn {
		churn += d
	}
	deps := len(in.directChurn)
	c := 0.0
	if deps > 0 {
		c = churn / float64(deps)
	}
	pChurn := 40 * c
	pMissing := math.Min(40, 15*float64(in.missingDirect)+6*float64(in.missingStruct))
	pLinks := math.Min(15, 3*float64(in.brokenLinks)+2*float64(in.brokenAnchors))
	pRelated := math.Min(10, 2.5*float64(in.related))
	t := math.Max(0, in.asOf.Sub(in.baseline).Hours()/24)
	pAge := 15 * (1 - math.Pow(2, -t/halfLifeFor(in.intent))) * (0.4 + 0.6*c)
	add := func(id string, pts float64, detail string) {
		if pts > 0 {
			f.Contributions = append(f.Contributions, world.Signal{ID: id, Points: round1(pts), Detail: detail})
		}
	}
	add("churn", pChurn, fmt.Sprintf("%d referenced files, weighted drift %.2f since the baseline", deps, c))
	add("missing", pMissing, fmt.Sprintf("%d referenced items no longer exist, %d structural references are broken", in.missingDirect, in.missingStruct))
	add("links", pLinks, fmt.Sprintf("%d broken links, %d broken anchors", in.brokenLinks, in.brokenAnchors))
	add("related", pRelated, plural(in.related, "linked doc became", "linked docs became")+" superseded")
	add("age", pAge, fmt.Sprintf("%d days; %s half-life %.0f d; damped by churn", f.AgeDays, in.intent, halfLifeFor(in.intent)))
	var sum float64
	for _, s := range f.Contributions {
		sum += s.Points
	}
	f.Score = int(math.Max(0, math.Min(100, math.Round(100-sum))))
	switch {
	case f.Score >= 70:
		f.Band = world.BandFresh
	case f.Score >= 40:
		f.Band = world.BandDrifting
	default:
		f.Band = world.BandStale
	}
	f.Reason = freshnessReason(&f, in)
	return f
}

func freshnessReason(f *world.Freshness, in *freshnessInput) string {
	switch {
	case in.missingDirect+in.missingStruct > 0:
		return fmt.Sprintf("%s: %d referenced items no longer exist", capital(f.Band), in.missingDirect+in.missingStruct)
	case in.brokenLinks+in.brokenAnchors > 0:
		return fmt.Sprintf("%s: %d broken links or anchors", capital(f.Band), in.brokenLinks+in.brokenAnchors)
	case f.Band == world.BandFresh:
		return "Fresh: nothing it depends on has moved since its baseline"
	}
	return capital(f.Band) + ": referenced files changed since the baseline"
}

var adrSupersededRe = regexp.MustCompile(`(?i)^status:\s*superseded by \[[^\]]*\]\(([^)]+)\)`)

// sortedKeys returns the keys of m sorted.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
