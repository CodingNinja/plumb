package lifecycle_test

import (
	"regexp"
	"testing"

	"plumb.app/backend/internal/engines/lifecycle"
)

var mdLink = regexp.MustCompile(`\[[^\]]*\]\([^)]*\)`)

// read runs lifecycle.Read on block for its nth Markdown link (0-based); the spans are every Markdown link.
func read(block string, n int, self string, head bool) lifecycle.Reading {
	var spans []lifecycle.Span
	for _, m := range mdLink.FindAllStringIndex(block, -1) {
		spans = append(spans, lifecycle.Span{Start: m[0], End: m[1]})
	}
	return lifecycle.Read(block, spans, n, lifecycle.Self{Number: self}, head)
}

// A supersession statement is about the containing document when its sentence names no other subject.
func TestStatementAboutThisDocument(t *testing.T) {
	type c struct {
		block string
		link  int
		self  string
		want  lifecycle.Direction
	}
	for _, tc := range []c{
		{"> This document is superseded by [the new guide](new.md).", 0, "", lifecycle.TargetSupersedesThis},
		{"Superseded on 2026-03-04 by [ADR-0007](0007-keep-it.md).", 0, "0003", lifecycle.TargetSupersedesThis},
		{"**Status:** superseded by [ADR-0007](0007-keep-it.md)", 0, "", lifecycle.TargetSupersedesThis},
		{"- Status: Superceded by [7. Keep it](0007-keep-it.md)", 0, "", lifecycle.TargetSupersedesThis},
		{"ADR-0003 was superseded by [ADR-0007](0007-keep-it.md).", 0, "0003", lifecycle.TargetSupersedesThis},
		{"Replaced by [v2](v2.md)", 0, "", lifecycle.TargetSupersedesThis},
		{"| Status | Superseded by [ADR-0007](0007-keep-it.md) |", 0, "", lifecycle.TargetSupersedesThis},
		{"This plan supersedes [the old plan](old.md).", 0, "", lifecycle.ThisSupersedesTarget},
		{"It replaces [setup](setup.md) for new installs.", 0, "", lifecycle.ThisSupersedesTarget},
		{"Replaces [old](old.md); not to be confused with [x](x.md)", 0, "", lifecycle.ThisSupersedesTarget},
		{"Date: 2026-03-04 · By: the lead · Supersedes: [ADR-0002](0002-old.md)", 0, "", lifecycle.ThisSupersedesTarget},
		// The weak forms count in the head of the document.
		{"Deprecated: see [new](new.md) instead.", 0, "", lifecycle.TargetSupersedesThis},
		{"This page is obsolete, read [new](new.md).", 0, "", lifecycle.TargetSupersedesThis},
	} {
		if got := read(tc.block, tc.link, tc.self, true); got.Direction != tc.want {
			t.Errorf("Read(%q) = %v, want %v", tc.block, got.Direction, tc.want)
		}
	}
}

// A statement whose sentence has a subject of its own says nothing about the document it is written in: an index
// that annotates its entries, a log that narrates, a table about other things, a note about a tool.
func TestStatementAboutSomethingElse(t *testing.T) {
	for _, tc := range []struct {
		block string
		link  int
	}{
		// An index line: the linked entry is the subject; its replacement is plain text.
		{"- [ADR-0003: Poll every minute](decisions/0003-poll.md): superseded by ADR-0007.", 0},
		{"- [ADR-0007: Push on change](decisions/0007-push.md): supersedes ADR-0003.", 0},
		// A log entry that narrates decisions, tickets and datasets.
		{"- 2026-03-04 Plan trimmed: scope.md deleted, ADR-0003 superseded by ADR-0007, see [the index](index.md).", 0},
		{"Ticket 32 is cancelled and replaced by ticket 52, as [the board](board.md) shows.", 0},
		{"The 2023 grid works but was superseded by [the 2026 grid](grid-2026.md).", 0},
		{"Written on the old kit, which has since been replaced by [the new tool](tool.md).", 0},
		// Another document's number is not this document.
		{"ADR-0002 was superseded by [ADR-0007](0007-keep-it.md).", 0},
		// A table about other things.
		{"| Bathymetry, 2023 grid | Yes (replaced by [a newer release](release.md)) | Keep |", 0},
		// Prose that merely uses the word.
		{"We replaced the cache and link to [the notes](notes.md) here.", 0},
		{"See [x](x.md).", 0},
		// A partial supersession is not a supersession of the whole document.
		{"Supersedes: [ADR-0002](0002-old.md) for real runs only", 0},
		// Hypothetical and negated statements.
		{"This should not be replaced by [the draft](draft.md) yet.", 0},
	} {
		if got := read(tc.block, tc.link, "0003", true); got.Direction != lifecycle.Unclear {
			t.Errorf("Read(%q) = %v, want Unclear", tc.block, got.Direction)
		}
	}
	// The weak forms further down a document are advice about one item, not a notice about the document.
	for _, block := range []string{"Do not call the old endpoint; use [the new API](api.md) instead.", "Deprecated: see [new](new.md) instead."} {
		if got := read(block, 0, "", false); got.Direction != lifecycle.Unclear {
			t.Errorf("below the head, Read(%q) = %v, want Unclear", block, got.Direction)
		}
	}
}

// When the subject is another linked document, the statement is about the two linked documents.
func TestStatementAboutTwoLinkedDocuments(t *testing.T) {
	for _, tc := range []struct {
		block string
		link  int
		want  lifecycle.Reading
	}{
		{"- [ADR-0003: Poll](0003-poll.md): superseded by [ADR-0007](0007-push.md).", 1, lifecycle.Reading{Direction: lifecycle.LinkSupersedesOther, Other: 0}},
		{"- [ADR-0003: Poll](0003-poll.md) (superseded by [ADR-0007](0007-push.md))", 1, lifecycle.Reading{Direction: lifecycle.LinkSupersedesOther, Other: 0}},
		{"| [0003](0003-poll.md) | Poll every minute | Superseded by [0007](0007-push.md) |", 1, lifecycle.Reading{Direction: lifecycle.LinkSupersedesOther, Other: 0}},
		{"- [ADR-0007: Push](0007-push.md) supersedes [ADR-0003](0003-poll.md).", 1, lifecycle.Reading{Direction: lifecycle.OtherSupersedesLink, Other: 0}},
	} {
		if got := read(tc.block, tc.link, "", false); got != tc.want {
			t.Errorf("Read(%q, link %d) = %+v, want %+v", tc.block, tc.link, got, tc.want)
		}
		// The subject link itself is the object of nothing.
		if got := read(tc.block, 0, "", false); got.Direction != lifecycle.Unclear {
			t.Errorf("Read(%q, link 0) = %+v, want Unclear", tc.block, got)
		}
	}
}

// Labels carry markup: bold, a quote marker, an admonition tag. None of it is a subject.
func TestStatementLabelsWithMarkup(t *testing.T) {
	for _, block := range []string{
		"**Status:** Superseded by [ADR-5](0005-new.md)",
		"> **Deprecated.** Replaced by [the new guide](new.md).",
		"> [!WARNING] This page was replaced by [the new guide](new.md).",
		"> Note, 2026-03-04: superseded by [the new guide](new.md).",
		"_Superseded by [ADR-5](0005-new.md)_",
	} {
		if got := read(block, 0, "", true); got.Direction != lifecycle.TargetSupersedesThis {
			t.Errorf("Read(%q) = %v, want the linked document to replace this one", block, got.Direction)
		}
	}
}
