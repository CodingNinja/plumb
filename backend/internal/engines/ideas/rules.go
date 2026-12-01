package ideas

import (
	"regexp"
	"time"
)

// Extractor ids written to ideas.extractor.
const (
	ExtractorSection = "rule:alternatives-section@1"
	ExtractorMADR    = "rule:madr-options@1"
	ExtractorTask    = "rule:abandoned-task@1"
)

// Thresholds and bounds.
const (
	// AbandonedAfter is how long before the tip's commit time the source's last change must be for an open idea
	// that nothing links to to count as abandoned.
	AbandonedAfter = 90 * 24 * time.Hour
	// MaxIdeasPerDoc bounds the ideas one document gives (S10).
	MaxIdeasPerDoc = 200
	// MaxTitleRunes and MaxSummaryRunes bound the text columns.
	MaxTitleRunes   = 120
	MaxSummaryRunes = 600
	// maxItemLines bounds how many continuation lines join one list item.
	maxItemLines = 8
)

// headingClass is what a matching heading says about its items.
type headingClass struct {
	re     *regexp.Regexp
	status Status
}

// headingClasses are the idea headings, as data, in priority order. Matched against the heading text with leading
// numbering removed.
var headingClasses = []headingClass{
	{regexp.MustCompile(`(?i)^(?:rejected|not chosen|options? not chosen|alternatives? (?:not chosen|rejected)|rejected (?:alternatives|options|ideas))\b`), Rejected},
	{regexp.MustCompile(`(?i)^out of scope\b`), Rejected},
	{regexp.MustCompile(`(?i)^(?:open questions?|unresolved(?: questions)?)\b`), OpenQuestion},
	{regexp.MustCompile(`(?i)^(?:deferred|later|future work|future ideas|parking lot|backlog|someday)\b`), Deferred},
	{regexp.MustCompile(`(?i)^(?:alternatives?(?: considered)?|options? considered|considered (?:alternatives|options)|ideas?|other options)\b`), Proposed},
}

// statusWords are explicit words that set an item's status, as data, in priority order. Matched against the text
// after the item's title (the whole text when it has no separate title).
var statusWords = []struct {
	re     *regexp.Regexp
	status Status
	chosen bool
}{
	{regexp.MustCompile(`(?i)^(?:chosen|accepted|adopted|selected|picked|the choice)\b`), "", true},
	{regexp.MustCompile(`(?i)^(?:rejected|declined|dismissed|ruled out|won't do|not doing|no go|dropped)\b`), Rejected, false},
	{regexp.MustCompile(`(?i)^(?:abandoned|obsolete|stale)\b`), Abandoned, false},
	{regexp.MustCompile(`(?i)^(?:deferred|postponed|parked|later|not now|on hold)\b`), Deferred, false},
	{regexp.MustCompile(`(?i)^(?:implemented|done|shipped|landed|completed)\b`), Implemented, false},
	{regexp.MustCompile(`(?i)^(?:exploring|investigating|in progress|spike|prototyping|being explored)\b`), Exploring, false},
	{regexp.MustCompile(`(?i)^(?:open question|open|unresolved|unknown)\b`), OpenQuestion, false},
	{regexp.MustCompile(`(?i)^(?:proposed|suggested|idea)\b`), Proposed, false},
}

// revisitPatterns find the condition under which an idea comes back, as data. The first capture group is the
// condition. They are matched against one sentence at a time.
var revisitPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:revisit|reconsider|re-evaluate|reevaluate|look again)(?: (?:this|it))?(?: (?:once|when|if|after|until|in|as soon as))?\s+(.+)`),
	regexp.MustCompile(`(?i)\bwait(?:ing)? (?:until|for|on)\s+(.+)`),
	regexp.MustCompile(`(?i)\b(?:blocked (?:on|by|until)|pending|depends on)\s+(.+)`),
	regexp.MustCompile(`(?i)\bnot (?:until|before)\s+(.+)`),
}

// completedLifecycle is the lifecycle_base value of a finished plan.
const completedLifecycle = "completed"
