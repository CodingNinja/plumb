package knowledge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
)

// pollenFiles is a small invented repository with the shapes that made get_authoritative disagree with its own data:
// a topic with one document ("pollination"), a document titled "Run log of the first conductor" among others that only
// use the word "run" in their body or a heading, an index page that links everything with a heading "Ingest", and the
// ingest specification that the instruction file links as its design.
var pollenFiles = map[string]string{
	"CLAUDE.md": "# Agent rules\n\nThe design of ingest is in [Ingest](docs/specs/ingest.md).\n",
	"README.md": "# Documentation index\n\n## Ingest\n\n- [Ingest](docs/specs/ingest.md)\n- [Rebuilds](docs/specs/rebuilds.md)\n" +
		"- [Pollination plan](docs/plans/pollination.md)\n- [Run book](docs/guides/run-book.md)\n- [Run log](docs/history/conductor-run-log.md)\n" +
		"- [Frames](docs/specs/frames.md)\n- [Swarms](docs/specs/swarms.md)\n",
	"docs/specs/ingest.md":              "# Ingest\n\nThe ingest reads each hive reading and stores it in grams.\n\n## Retries\n\nA failed reading is retried 3 times.\n",
	"docs/specs/rebuilds.md":            "# Rebuilds\n\nA rebuild replaces the frames of a hive.\n\n## Run\n\nStart from the weakest hive. Run it at dawn.\n",
	"docs/specs/frames.md":              "# Frames\n\nA frame holds comb. Run a finger along the frame to check it.\n",
	"docs/specs/swarms.md":              "# Swarms\n\nA swarm leaves in spring. Do not run after it.\n",
	"docs/guides/run-book.md":           "# Book of chores\n\nRun the smoker before each visit.\n",
	"docs/plans/pollination.md":         "# Pollination plan\n\nMove the hives to the orchard in April.\n",
	"docs/history/conductor-run-log.md": "# Run log of the first conductor\n\nThe first conductor left the north hive at dawn.\n",
}

// TestAuthoritativeMessagesAgreeWithTheirData (P5): a message agrees with the data beside it. One candidate is said
// plainly; "contested" always names the other document; a reason never cites the base every score starts with; a
// document that only has a word of the topic in its body is not the one to trust; an index page is not the source of
// truth for a topic; a topic nothing covers says so. It runs in the four copy states: get_authoritative reads the copy
// the caller is in (a worktree snapshot or the default branch's), so each must give the same answers.
func TestAuthoritativeMessagesAgreeWithTheirData(t *testing.T) {
	states := []struct {
		name  string
		setup func(h *harness, dir string) string // changes the copy and returns the path to ask about
	}{
		{"checkout equal to the default branch", func(h *harness, dir string) string { return dir }},
		{"one local commit ahead of the remote", func(h *harness, dir string) string {
			remote := filepath.Join(filepath.Dir(dir), filepath.Base(dir)+"-remote.git")
			h.git(dir, "init", "-q", "--bare", "-b", "main", remote)
			h.git(dir, "remote", "add", "origin", remote)
			h.git(dir, "push", "-q", "origin", "main")
			writeAt(t, dir, "docs/notes/ahead.md", "# Ahead note\n\nA local commit the remote has not seen.\n")
			h.git(dir, "add", ".")
			h.git(dir, "commit", "-q", "-m", "ahead")
			return dir
		}},
		{"uncommitted files", func(h *harness, dir string) string {
			writeAt(t, dir, "docs/notes/draft.md", "# Draft note\n\nNot committed yet.\n")
			return dir
		}},
		{"inside a linked worktree", func(h *harness, dir string) string {
			wt := filepath.Join(filepath.Dir(dir), filepath.Base(dir)+"-wt")
			h.git(dir, "worktree", "add", "-q", "-b", "feature", wt)
			writeAt(t, wt, "docs/notes/wt.md", "# Worktree note\n\nWritten in the linked worktree.\n")
			return wt
		}},
	}
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			h := newHarness(t)
			dir := h.readToolsRepoWith(pollenFiles)
			where := st.setup(h, dir)
			rt := h.env.Daemon.Runtime(mustTarget(t, h, dir).Repo.ID())
			if _, err := rt.Reconcile(t.Context()); err != nil {
				t.Fatal(err)
			}
			daemontest.WaitIdle(t, rt)

			ask := func(topic string) gen.KnowledgeAuthoritativeResult {
				t.Helper()
				var res gen.KnowledgeAuthoritativeResult
				if err := h.call(gen.MethodKnowledgeGetAuthoritative, map[string]any{"topic": topic, "repo_path": where}, &res); err != nil {
					t.Fatalf("get_authoritative %q: %v", topic, err)
				}
				for _, c := range res.Candidates {
					if strings.Contains(c.Why, "every document starts here") || strings.Contains(c.Why, "contested by another document") {
						t.Errorf("%q: %s: a reason no reader can use: %q", topic, c.Doc.Path, c.Why)
					}
				}
				if res.Contested {
					if strings.Count(res.Message, ".md") < 2 {
						t.Errorf("%q: contested without naming both documents: %q", topic, res.Message)
					}
				}
				if strings.Contains(res.Message, "Unsure") && len(res.Candidates) < 2 {
					t.Errorf("%q: unsure with %d candidates: %q", topic, len(res.Candidates), res.Message)
				}
				return res
			}

			one := ask("pollination")
			if len(one.Candidates) != 1 || one.Candidates[0].Doc.Path != "docs/plans/pollination.md" {
				t.Fatalf("pollination: candidates %+v, want docs/plans/pollination.md alone", one.Candidates)
			}
			if one.Contested || !strings.Contains(one.Message, "docs/plans/pollination.md") {
				t.Errorf("pollination: contested %v, message %q", one.Contested, one.Message)
			}

			run := ask("run log")
			if len(run.Candidates) == 0 || run.Candidates[0].Doc.Path != "docs/history/conductor-run-log.md" {
				t.Fatalf("run log: candidates %+v, want docs/history/conductor-run-log.md first", run.Candidates)
			}
			for _, c := range run.Candidates[1:] {
				t.Errorf("run log: %s is a candidate; it has the word 'run' in its body or a heading only", c.Doc.Path)
			}
			if strings.Contains(run.Message, "rebuilds.md") || (run.SourceOfTruth != nil && run.SourceOfTruth.Path != "docs/history/conductor-run-log.md") {
				t.Errorf("run log: trusted %+v, message %q", run.SourceOfTruth, run.Message)
			}

			ing := ask("ingest")
			if len(ing.Candidates) == 0 || ing.Candidates[0].Doc.Path != "docs/specs/ingest.md" {
				t.Fatalf("ingest: candidates %+v, want docs/specs/ingest.md first", ing.Candidates)
			}
			if ing.SourceOfTruth != nil && ing.SourceOfTruth.Path != "docs/specs/ingest.md" || strings.Contains(ing.Message, "README.md") {
				t.Errorf("ingest: trusted %+v, message %q: the index page is no source of truth", ing.SourceOfTruth, ing.Message)
			}

			// A topic that is a document's own path: that document leads, and the message names it, not "unsure".
			own := ask("docs/specs/ingest.md")
			if len(own.Candidates) == 0 || own.Candidates[0].Doc.Path != "docs/specs/ingest.md" {
				t.Fatalf("a document's own path: candidates %+v, want docs/specs/ingest.md first", own.Candidates)
			}
			if strings.Contains(own.Message, "Unsure") || !strings.Contains(own.Message, "docs/specs/ingest.md") {
				t.Errorf("a document's own path: message %q", own.Message)
			}

			// The right document is not in the repository's history (kept out of git): only documents that share the
			// word "run" exist, and none is called the one to trust.
			gone := ask("run schedule")
			if len(gone.Candidates) != 0 || gone.SourceOfTruth != nil || gone.Message != "No document has this in its title, file name or headings. Search the text of the documents, or ask again with a path." {
				t.Errorf("run schedule: candidates %+v, trusted %+v, message %q", gone.Candidates, gone.SourceOfTruth, gone.Message)
			}

			none := ask("quarterly budget")
			if len(none.Candidates) != 0 || none.SourceOfTruth != nil || none.Contested || none.Message != "No document has this in its title, file name or headings. Search the text of the documents, or ask again with a path." {
				t.Errorf("quarterly budget: candidates %+v, trusted %+v, message %q; want a plain 'nothing covers this'", none.Candidates, none.SourceOfTruth, none.Message)
			}
		})
	}
}

func writeAt(t *testing.T, dir, rel, body string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
