package integrity_test

import (
	"testing"

	"plumb.app/backend/internal/engines/integrity"
)

func deletedTree(paths ...string) *integrity.Tree {
	t := &integrity.Tree{DeletedPaths: map[string]integrity.Deletion{}}
	for _, p := range paths {
		t.DeletedPaths[p] = integrity.Deletion{Commit: "a1b2c3d4", At: 1, Date: "2026-03-03"}
	}
	return t
}

func narrMention(target, sentence string, line int) integrity.Link {
	return integrity.Link{Kind: integrity.KindPathMention, Raw: "`" + target + "`", Written: target, TargetFile: target,
		Status: integrity.StatusMissingFile, Line: line, Sentence: sentence}
}

// A sentence that itself says its target is gone records the change; it is not a pointer into a dead end.
func TestNarratedRemovalIsNotADeadMention(t *testing.T) {
	tree := deletedTree("docs/specs/scope.md", "tests/fixtures/old/real", "design/plans", "scripts/old.sh")
	narrated := []integrity.Link{
		narrMention("docs/specs/scope.md", "Set the old decision to superseded, delete `docs/specs/scope.md`, and take the milestones out.", 3),
		narrMention("tests/fixtures/old/real", "The fixture is two boxes in `tests/fixtures/old/real/` (since removed: the source changed).", 5),
		narrMention("design/plans", "Tickets live elsewhere; `tickets/`, `design/plans/` and the workflow scripts are gone.", 7),
		narrMention("scripts/old.sh", "`scripts/old.sh` was renamed to something shorter last week.", 9),
		narrMention("scripts/old.sh", "We no longer ship `scripts/old.sh`.", 11),
	}
	for _, l := range narrated {
		cands, err := integrity.Findings([]integrity.Doc{{ID: "d", Path: "docs/notes/handover.md", Links: []integrity.Link{l}}}, tree)
		if err != nil || len(cands) != 0 {
			t.Errorf("%q: %d findings (%v), want none", l.Sentence, len(cands), err)
		}
	}
	// The other direction: a sentence that sends the reader to the deleted file is still a dead mention, and the
	// target's own words ("removed/", "old") do not make the sentence a narration.
	pointing := []integrity.Link{
		narrMention("scripts/old.sh", "Run `scripts/old.sh` before every release.", 3),
		narrMention("docs/specs/scope.md", "The scope is in `docs/specs/scope.md`.", 5),
		narrMention("design/plans", "", 7), // no sentence read: nothing to go on, so the finding stands
		// Calling a thing old or replaced is not saying the file is gone.
		narrMention("docs/specs/scope.md", "The old steps in `docs/specs/scope.md` described a manual download; the new job replaces them.", 9),
	}
	for _, l := range pointing {
		cands, err := integrity.Findings([]integrity.Doc{{ID: "d", Path: "docs/guide.md", Links: []integrity.Link{l}}}, tree)
		if err != nil || len(cands) != 1 || cands[0].Rule != integrity.RuleMissingReference {
			t.Errorf("%q: got %d findings (%v), want one missing_reference", l.Sentence, len(cands), err)
		}
	}
	removedDir := deletedTree("removed/notes.md")
	l := narrMention("removed/notes.md", "See `removed/notes.md` for the steps.", 2)
	if cands, _ := integrity.Findings([]integrity.Doc{{ID: "d", Path: "docs/guide.md", Links: []integrity.Link{l}}}, removedDir); len(cands) != 1 {
		t.Errorf("a path whose own name says 'removed' was read as a narration: %d findings", len(cands))
	}
}

// A document that both links and mentions one missing file states one fact, reported once (by the link).
func TestLinkAndMentionOfOneTargetAreOneFinding(t *testing.T) {
	tree := deletedTree("docs/plans/run-log.md")
	doc := integrity.Doc{ID: "d", Path: "docs/plans/handover.md", Links: []integrity.Link{
		{Kind: "inline", Raw: "[the log](run-log.md)", Written: "run-log.md", TargetFile: "docs/plans/run-log.md", Status: integrity.StatusMissingFile, Line: 16},
		narrMention("docs/plans/run-log.md", "Append to `docs/plans/run-log.md` as you go.", 16),
		narrMention("docs/plans/run-log.md", "Read `docs/plans/run-log.md` first.", 40),
	}}
	cands, err := integrity.Findings([]integrity.Doc{doc}, tree)
	if err != nil || len(cands) != 1 || cands[0].Rule != integrity.RuleBrokenLink {
		t.Fatalf("got %d findings (%v), want the one broken link", len(cands), err)
	}
}

type stubDisk map[string]integrity.DiskState

func (d stubDisk) Lookup(p string) integrity.DiskState { return d[p] }

// A file kept out of git on purpose (in the working copy, or covered by an ignore rule) is not deleted, even when
// history shows the commit that stopped tracking it.
func TestKeptOutOfGitIsNotDeleted(t *testing.T) {
	tree := deletedTree("docs/plans/run-log.md", "data/cache/index.json", "docs/gone.md")
	tree.Disk = stubDisk{"docs/plans/run-log.md": "ignored", "data/cache/index.json": "ignored_absent"}
	doc := integrity.Doc{ID: "d", Path: "docs/guide.md", Links: []integrity.Link{
		narrMention("docs/plans/run-log.md", "Append to `docs/plans/run-log.md`.", 2),
		{Kind: "inline", Raw: "[log](plans/run-log.md)", Written: "plans/run-log.md", TargetFile: "docs/plans/run-log.md", Status: integrity.StatusMissingFile, Line: 3},
		narrMention("data/cache/index.json", "The cache index is `data/cache/index.json`.", 4),
		narrMention("docs/gone.md", "Read `docs/gone.md`.", 5),
	}}
	cands, err := integrity.Findings([]integrity.Doc{doc}, tree)
	if err != nil || len(cands) != 1 || cands[0].Subject.Line != 5 {
		t.Fatalf("got %d findings (%v), want only the really deleted docs/gone.md on line 5: %+v", len(cands), err, cands)
	}
	if !tree.KeptOutOfGit("data/cache/index.json") || tree.KeptOutOfGit("docs/gone.md") {
		t.Error("KeptOutOfGit disagrees with the disk")
	}
}

// What replaced a deleted file is claimed only on evidence: the same file name in another folder, never a merely
// similar name next door.
func TestReplacementNeedsEvidence(t *testing.T) {
	tree := deletedTree("docs/plans/run-log.md", "scripts/setup.sh")
	tree.Files = []string{"docs/plans/run-brief.md", "tools/setup.sh"}
	if got := tree.SameNameElsewhere("docs/plans/run-log.md"); got != "" {
		t.Errorf("a similar name was offered as the replacement: %q", got)
	}
	if got := tree.SameNameElsewhere("scripts/setup.sh"); got != "tools/setup.sh" {
		t.Errorf("SameNameElsewhere = %q, want tools/setup.sh", got)
	}
	tree.Files = append(tree.Files, "ci/setup.sh")
	if got := tree.SameNameElsewhere("scripts/setup.sh"); got != "" {
		t.Errorf("two files of the same name: %q offered, want none", got)
	}
}
