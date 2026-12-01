package tripwires

import (
	"path"
	"regexp"
	"strings"
)

// A document watch is a path_glob watch whose pattern is one document's exact path (no * or ?): it fires when that
// document's text changes after the decision's date, not when a file turns up (dp-02). Plumb suggests one for every
// repository document a decision links to, because those are the documents that could change the decision.

// MaxLinkedDocs bounds the document watches suggested for one decision.
const MaxLinkedDocs = 6

var mdLink = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)`)

// IsDocWatch reports whether a watch of this kind and pattern is a document watch.
func IsDocWatch(kind, pattern string) bool {
	return kind == KindPathGlob && pattern != "" && !strings.ContainsAny(pattern, "*?") &&
		!strings.HasSuffix(pattern, "/") && looksLikeFile(pattern)
}

// LinkedDocs lists, in order of first appearance, the repository paths the Markdown links of texts point to, taken
// relative to the folder of sourcePath (the decision's own document). Web and mail links, same-page anchors, the
// decision's own document and links that leave the repository are skipped; at most MaxLinkedDocs are returned.
func LinkedDocs(sourcePath string, texts ...string) []string {
	var out []string
	seen := map[string]bool{sourcePath: true}
	for _, text := range texts {
		for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
			l := m[1]
			if i := strings.IndexAny(l, "#?"); i >= 0 {
				l = l[:i]
			}
			if l == "" || strings.Contains(l, ":") {
				continue
			}
			p := path.Join(path.Dir(sourcePath), l)
			if strings.HasPrefix(l, "/") {
				p = path.Clean(strings.TrimPrefix(l, "/"))
			}
			if p == "." || p == ".." || strings.HasPrefix(p, "../") || seen[p] || len(p) > MaxPatternLen || !looksLikeFile(p) {
				continue
			}
			seen[p] = true
			if out = append(out, p); len(out) == MaxLinkedDocs {
				return out
			}
		}
	}
	return out
}

// DocWatches is one suggested document watch per path (the caller has checked each is a document of the snapshot).
func DocWatches(repoID, decisionKey string, paths []string) []SuggestedWatch {
	out := make([]SuggestedWatch, 0, len(paths))
	for _, p := range paths {
		out = append(out, SuggestedWatch{ID: WatchID(repoID, decisionKey, KindPathGlob, p), DecisionKey: decisionKey,
			Kind: KindPathGlob, Pattern: p, Text: WatchText(KindPathGlob, p), Ordinal: len(out)})
	}
	return out
}

// DropUsedKeywords removes the keyword watches whose word the decision's own text (what was decided, what follows)
// uses: that word stays in the design for normal reasons, so seeing it again says nothing. The rest keep their
// order and are numbered again.
func DropUsedKeywords(ws []SuggestedWatch, texts ...string) []SuggestedWatch {
	var words []string
	for _, w := range ws {
		if w.Kind == KindKeyword {
			words = append(words, w.Pattern)
		}
	}
	if len(words) == 0 {
		return ws
	}
	used := TextsWithWord(words, texts)
	out := ws[:0:0]
	for _, w := range ws {
		if w.Kind == KindKeyword && used[strings.ToLower(w.Pattern)] > 0 {
			continue
		}
		w.Ordinal = len(out)
		out = append(out, w)
	}
	return out
}

// docChangedTitle and docChangedSummary say, in plain words, that a document a decision rests on changed.
func docChangedTitle(h *Hit) string {
	return docSubject(h.Path) + " changed after the decision " + quoteTitle(h)
}

func docSubject(p string) string {
	n := strings.TrimSuffix(path.Base(p), path.Ext(p))
	n = strings.NewReplacer("-", " ", "_", " ").Replace(n)
	if n == "" {
		return path.Base(p)
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

func quoteTitle(h *Hit) string {
	if h.DecisionTitle == "" {
		return h.DecisionKey
	}
	return "“" + h.DecisionTitle + "”"
}
