package proposals

import (
	"errors"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

const guide = "# Guide\n\nFrames time out after 50 ms.\n\nMore text.\n"

const timeoutPatch = `--- a/docs/guide.md
+++ b/docs/guide.md
@@ -1,4 +1,4 @@
 # Guide

-Frames time out after 50 ms.
+Frames time out after 100 ms.

`

func TestProposalsPatchApplies(t *testing.T) {
	hs, err := parsePatch(timeoutPatch)
	if err != nil {
		t.Fatal(err)
	}
	got, err := applyPatch(guide, hs)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(guide, "50 ms", "100 ms", 1); got != want {
		t.Fatalf("applied = %q, want %q", got, want)
	}
	// Moved down by an inserted heading: still found within the fuzz window.
	if _, err := applyPatch("# Top\n\n"+guide, hs); err != nil {
		t.Errorf("offset hunk: %v", err)
	}
	// The removed line changed: the patch no longer fits; its reverse fits the patched file.
	if _, err := applyPatch(strings.Replace(guide, "50 ms", "70 ms", 1), hs); !errors.Is(err, errNoFit) {
		t.Errorf("changed file: err = %v, want errNoFit", err)
	}
	if _, err := applyPatch(got, reverse(hs)); err != nil {
		t.Errorf("reverse on patched file: %v", err)
	}
}

func TestProposalsPatchRefusesBadInput(t *testing.T) {
	for name, p := range map[string]string{
		"no hunk":    "just words\n",
		"two files":  "--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n--- a/y\n+++ b/y\n@@ -1 +1 @@\n-a\n+b\n",
		"bad header": "@@ nonsense @@\n-a\n",
		"stray line": "@@ -1 +1 @@\n-a\n*b\n",
	} {
		if _, err := parsePatch(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestProposalsUnifiedDiffRoundTrips(t *testing.T) {
	newText := strings.Replace(guide, "50 ms", "100 ms", 1) + "Added line.\n"
	d := unifiedDiff("docs/guide.md", guide, newText)
	hs, err := parsePatch(d)
	if err != nil {
		t.Fatalf("diff %q: %v", d, err)
	}
	if got, err := applyPatch(guide, hs); err != nil || got != newText {
		t.Fatalf("diff applied = %q, %v; want %q", got, err, newText)
	}
	if unifiedDiff("x", "same\n", "same\n") != "" {
		t.Error("equal texts produced a diff")
	}
}

func TestProposalsEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	content := "new\n"
	r := &row{
		Kind: gen.ProposalKindChange, Status: gen.ProposalStatusPending, CreatedAt: now.Add(-time.Hour),
		Payload: &payload{NewContent: &content}, BaseBlob: blobID([]byte("old\n"), ""),
	}
	cases := []struct {
		name   string
		cur    string
		exists bool
		want   gen.ProposalStatus
	}{
		{"base matches", "old\n", true, gen.ProposalStatusPending},
		{"already there", "new\n", true, gen.ProposalStatusObservedInGit},
		{"file moved on", "other\n", true, gen.ProposalStatusOutdated},
		{"crlf base", "old\r\n", true, gen.ProposalStatusOutdated}, // a different blob: the base no longer matches
	}
	for _, c := range cases {
		f := evaluate(r, nil, []byte(c.cur), c.exists)
		if got, note := effective(r, &f, now); got != c.want || (got != gen.ProposalStatusPending && note == "") {
			t.Errorf("%s: status %s (%q), want %s", c.name, got, note, c.want)
		}
	}
	old := *r
	old.Kind, old.CreatedAt = gen.ProposalKindDecision, now.Add(-31*24*time.Hour)
	if got, _ := effective(&old, &fit{}, now); got != gen.ProposalStatusExpired {
		t.Errorf("31-day-old decision: %s, want expired", got)
	}
}

func TestProposalsCRLFKept(t *testing.T) {
	hs, err := parsePatch(timeoutPatch)
	if err != nil {
		t.Fatal(err)
	}
	cur := strings.ReplaceAll(guide, "\n", "\r\n")
	r := &row{Kind: gen.ProposalKindChange, Payload: &payload{}}
	f := evaluate(r, hs, []byte(cur), true)
	if !f.applies || !strings.Contains(string(f.result), "100 ms.\r\n") || strings.Count(string(f.result), "\n") != strings.Count(string(f.result), "\r\n") {
		t.Fatalf("CRLF fit = %+v, result %q", f.applies, f.result)
	}
}

func TestProposalsRelPathRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"../x.md", ".git/config", "a/.git/HEAD", "/etc/passwd"} {
		if _, err := relPath(root, p); err == nil {
			t.Errorf("%s: accepted", p)
		}
	}
	if got, err := relPath(root, root+"/docs/a.md"); err != nil || got != "docs/a.md" {
		t.Errorf("absolute inside root = %q, %v", got, err)
	}
}
