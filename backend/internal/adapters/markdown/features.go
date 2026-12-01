package markdown

import (
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/markdown/doc"
)

// Heading vocabularies of the structure rows of APP_DESIGN §10.7. Headings
// are compared lowercase, trimmed, without trailing colons.
var (
	adrHeadings = setOf("status", "context", "decision", "consequences", "decision outcome",
		"considered options", "options considered", "context and problem statement", "decision drivers")
	investigationHeadings = setOf("hypothesis", "findings", "conclusion", "conclusions", "next steps")
	installHeadings       = setOf("prerequisites", "install", "installation", "setup", "getting started")
	shellLanguages        = setOf("sh", "bash", "shell", "zsh", "console", "fish", "shell-session", "shellsession")
)

var (
	datedHeading   = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	versionHeading = regexp.MustCompile(`^\[?v?\d+\.\d+(\.\d+)?([-+][0-9A-Za-z.-]+)?\]?(\s|$)`)
	hexLiteral     = regexp.MustCompile(`\b0x[0-9a-fA-F]{2,}\b`)
	httpEndpoint   = regexp.MustCompile(`\b(?:GET|POST|PUT|PATCH|DELETE)\s+/[\w{}/.:~-]*`)
	offsetRow      = regexp.MustCompile(`(?im)^\s*\|[^\n]*\boffset\b[^\n]*\|`)
	futureModal    = regexp.MustCompile(`(?i)\b(?:will|would|shall|should|could|might|may|propos(?:e|es|ed|al)|we'll|let's)\b`)
	sentenceEnd    = regexp.MustCompile(`[.!?]+(?:\s|$)`)
)

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func headingKey(h string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(h)), ": ")
}

// features computes the structure feature vector, sorted by name
// (decisions/m3a-16-markdown-adapter.md lists the features). body is the
// normalised text. The one prose-dependent feature, future_modal_ratio, is 0
// when prose is false (the document is not English).
func features(d *doc.ParsedDocument, body string, tasks doc.TaskCounts, prose bool) []contract.Feature {
	var headings, adr, investigation, install, dated, versions int
	for i := range d.Sections {
		s := &d.Sections[i]
		if s.Level == 0 {
			continue
		}
		headings++
		key := headingKey(s.Heading)
		if adrHeadings[key] {
			adr++
		}
		if investigationHeadings[key] {
			investigation++
		}
		if installHeadings[key] {
			install++
		}
		if datedHeading.MatchString(s.Heading) {
			dated++
		}
		if versionHeading.MatchString(strings.TrimSpace(s.Heading)) {
			versions++
		}
	}
	var shell int
	for i := range d.CodeBlocks {
		if shellLanguages[d.CodeBlocks[i].Language] {
			shell++
		}
	}
	var listItems int
	for i := range d.TextBlocks {
		if d.TextBlocks[i].Kind == doc.TextListItem {
			listItems++
		}
	}
	var density float64
	if listItems > 0 {
		density = float64(tasks.Total) / float64(listItems)
	}
	var modal float64
	if prose {
		modal = futureModalRatio(d.TextBlocks)
	}
	fs := []contract.Feature{
		{Name: "adr_headings", Value: float64(adr)},
		{Name: "code_blocks", Value: float64(len(d.CodeBlocks))},
		{Name: "dated_headings", Value: float64(dated)},
		{Name: "future_modal_ratio", Value: modal},
		{Name: "headings", Value: float64(headings)},
		{Name: "hex_literals", Value: float64(len(hexLiteral.FindAllStringIndex(body, -1)))},
		{Name: "http_endpoints", Value: float64(len(httpEndpoint.FindAllStringIndex(body, -1)))},
		{Name: "install_headings", Value: float64(install)},
		{Name: "investigation_headings", Value: float64(investigation)},
		{Name: "list_items", Value: float64(listItems)},
		{Name: "offset_table_rows", Value: float64(len(offsetRow.FindAllStringIndex(body, -1)))},
		{Name: "shell_blocks", Value: float64(shell)},
		{Name: "task_density", Value: density},
		{Name: "version_headings", Value: float64(versions)},
	}
	slices.SortFunc(fs, func(a, b contract.Feature) int { return strings.Compare(a.Name, b.Name) })
	return fs
}

// futureModalRatio is the share of sentences of prose blocks (headings
// excluded) that hold a future or proposal modal.
func futureModalRatio(blocks []doc.TextBlock) float64 {
	var sentences, modal int
	for i := range blocks {
		if blocks[i].Kind == doc.TextHeading {
			continue
		}
		for _, s := range sentenceEnd.Split(blocks[i].Text, -1) {
			if strings.TrimSpace(s) == "" {
				continue
			}
			sentences++
			if futureModal.MatchString(s) {
				modal++
			}
		}
	}
	if sentences == 0 {
		return 0
	}
	return float64(modal) / float64(sentences)
}
