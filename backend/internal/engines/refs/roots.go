package refs

import (
	"path"
	"slices"
	"strings"
)

// Doc is one document as Roots sees it.
type Doc struct {
	UID  string
	Path string
	// Intent is snapshot_documents.intent ("" before the intent engine ran).
	Intent string
	// Agent is true for an agent instruction file (the agent-instructions adapter's files), whatever its intent.
	Agent bool
	// Links are the repository paths the document links to: the target files, documents and directories of its
	// links@1 edges. Only README documents' links are read (for the ADR directories they list).
	Links []string
}

// IntentAgentInstructions is the intent value of agent instruction files.
const IntentAgentInstructions = "agent_instructions"

// adrDirs are the ADR directories (§10.4 adr adapter): a directory is one when its path is, or ends on a path
// component boundary with, one of these.
var adrDirs = [...]string{"docs/adr", "docs/decisions", "architecture/decisions", "adr"}

// Roots returns the uids of the root set R (§10.5), sorted, for orphans, islands and authority:
//
//   - README* files at most MaxReadmeDepth directories deep;
//   - docs/index.md (also .markdown and .mdx) and docs/README*;
//   - SUMMARY.md at any depth;
//   - the documents named by nav (repository paths from the mkdocs, docusaurus and vitepress configs);
//   - agent instruction files (Intent agent_instructions or Agent set);
//   - every document under an ADR directory that a README root links to (a link to a document in the directory, or
//     to the directory itself).
//
// Matching of names and directories ignores ASCII case.
func Roots(docs []Doc, nav []string) []string {
	navSet := map[string]bool{}
	for _, n := range nav {
		navSet[clean(n)] = true
	}
	var uids []string
	listed := map[string]bool{} // ADR directories (lower-case) a README links to
	for i := range docs {
		d := &docs[i]
		p := clean(d.Path)
		if isRoot(p, d, navSet) {
			uids = append(uids, d.UID)
		}
		if isReadme(p) {
			for _, l := range d.Links {
				if dir, ok := adrDirOf(strings.ToLower(clean(l)) + "/x"); ok {
					listed[dir] = true
				}
			}
		}
	}
	for i := range docs {
		d := &docs[i]
		if dir, ok := adrDirOf(strings.ToLower(clean(d.Path))); ok && listed[dir] {
			uids = append(uids, d.UID)
		}
	}
	slices.Sort(uids)
	return slices.Compact(uids)
}

func isRoot(p string, d *Doc, nav map[string]bool) bool {
	if isReadme(p) || d.Agent || d.Intent == IntentAgentInstructions || nav[p] {
		return true
	}
	low := strings.ToLower(p)
	base := path.Base(low)
	if base == "summary.md" {
		return true
	}
	if path.Dir(low) == "docs" {
		stem := strings.TrimSuffix(base, path.Ext(base))
		return stem == "index" || strings.HasPrefix(base, "readme")
	}
	return false
}

// isReadme reports whether p is a README* file at most MaxReadmeDepth directories deep.
func isReadme(p string) bool {
	dir, base := path.Split(strings.ToLower(p))
	if !strings.HasPrefix(base, "readme") {
		return false
	}
	return strings.Count(strings.Trim(dir, "/"), "/")+boolInt(dir != "") <= MaxReadmeDepth
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// adrDirOf returns the nearest ancestor directory of the lower-case path p that is an ADR directory.
func adrDirOf(p string) (string, bool) {
	for dir := path.Dir(p); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
		for _, a := range adrDirs {
			if dir == a || strings.HasSuffix(dir, "/"+a) {
				return dir, true
			}
		}
	}
	return "", false
}

// clean returns p without a leading "./" or "/".
func clean(p string) string { return strings.TrimPrefix(strings.TrimPrefix(p, "./"), "/") }
