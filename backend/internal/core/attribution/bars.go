package attribution

// The kinds of attribution Plumb makes (design/ideas.ai-curator.md section 1). A kind is an open string: a kind
// that is not in the table below is never shown as fact (Decide says "not sure").
const (
	// DocSystem: a document belongs to a system. Subject is the document, Target the system.
	DocSystem Kind = "doc.system"
	// SystemSourceOfTruth: which document is a system's source of truth. Subject is the system.
	SystemSourceOfTruth Kind = "system.source_of_truth"
	// SystemSummary: which document (and paragraph) describes a system. Subject is the system.
	SystemSummary Kind = "system.summary"
	// DocKind: what kind of document something is (guide, decision, spec...). Subject is the document.
	DocKind Kind = "doc.kind"
	// DocCompeting: a document covers the same ground as another ("competing"). Subject is the document.
	DocCompeting Kind = "doc.competing"
	// ClaimTarget: a document's claim points at code, a symbol or a file. Subject is the claim.
	ClaimTarget Kind = "claim.target"
	// FindingSubject: which document or file a finding is about. Subject is the finding.
	FindingSubject Kind = "finding.subject"
	// KnowledgeOwner: a decision, idea or open question belongs to a system or a document.
	KnowledgeOwner Kind = "knowledge.owner"
	// CodeSystem: a code file belongs to a system. Subject is the file.
	CodeSystem Kind = "code.system"
	// DocStatus: a document is authoritative, superseded, or the same as another. Subject is the document.
	DocStatus Kind = "doc.status"
	// DocChange: when a document last changed and who changed it (freshness hangs on this). Subject is the document.
	DocChange Kind = "doc.change"
)

// Bar is what one kind of attribution must reach before it is shown as fact, and how a screen words it when it
// does not.
type Bar struct {
	// MinConfidence is the lowest confidence (0 to 1) that is shown as fact.
	MinConfidence float64
	// MinMargin is the smallest lead (0 to 1) over the next-best candidate; a closer race is "not sure".
	MinMargin float64
	// Unsure is the plain-words line shown instead of a guess; %s is the subject's name.
	Unsure string
	// Missing is the plain-words line when there is no candidate at all; %s is the subject's name. It never
	// asserts the opposite ("Weather has no documents"): it says what Plumb found.
	Missing string
}

// bars is the one table of bars, one row per kind. The numbers start conservative (a wrong link shown as fact
// costs more than a "not sure"); they are tuned later from Accept / Not This labels (ac-09). Change a bar here and
// nowhere else.
var bars = map[Kind]Bar{
	DocSystem: {0.80, 0.20,
		"Not sure which system %s belongs to.",
		"Plumb found no system that %s belongs to."},
	SystemSourceOfTruth: {0.85, 0.25,
		"Not sure which document is the main one for %s.",
		"Plumb found no main document for %s."},
	SystemSummary: {0.85, 0.25,
		"Not sure which document describes %s.",
		"Plumb found no document that describes %s."},
	DocKind: {0.75, 0.20,
		"Not sure what kind of document %s is.",
		"Plumb couldn't tell what kind of document %s is."},
	DocCompeting: {0.85, 0.20,
		"Not sure whether another document covers the same ground as %s.",
		"Plumb found no other document that covers the same ground as %s."},
	ClaimTarget: {0.80, 0.20,
		"Not sure which code or file %s points at.",
		"Plumb found no code or file that %s points at."},
	FindingSubject: {0.80, 0.20,
		"Not sure which document or file %s is about.",
		"Plumb found no document or file that %s is about."},
	KnowledgeOwner: {0.80, 0.20,
		"Not sure which system or document %s belongs to.",
		"Plumb found no system or document that %s belongs to."},
	CodeSystem: {0.75, 0.20,
		"Not sure which system %s belongs to.",
		"Plumb found no system that %s belongs to."},
	DocStatus: {0.90, 0.25,
		"Not sure whether %s is current, replaced, or a copy of another document.",
		"Plumb found nothing that says whether %s is current or replaced."},
	DocChange: {0.90, 0.25,
		"Not sure when %s last changed or who changed it.",
		"Plumb found no change to %s it can be sure of."},
}

// BarFor returns the bar for kind, and false when the kind has none (such an attribution is never shown as fact).
func BarFor(k Kind) (Bar, bool) {
	b, ok := bars[k]
	return b, ok
}
