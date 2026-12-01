package ideas

import (
	"path"
	"regexp"
	"strings"
)

// Roles of a document an idea links to.
const (
	// RoleWrittenUpIn is a document that writes the idea up ("Written up in / for ...").
	RoleWrittenUpIn = "written_up_in"
	// RoleRelatesTo is any other document the line links to.
	RoleRelatesTo = "relates_to"
)

// RelatedDoc is a repository document an idea's line links to.
type RelatedDoc struct {
	// Path is the repository-relative path (anchor removed); Title is the link's text.
	Path, Title, Role string
}

// Milestone is the milestone a revisit condition names, found in the repository's plans.
type Milestone struct {
	// ID is the token in the condition ("M4b"), Name its name ("M4b Weather view"), Path the plan that names it.
	ID, Name, Path string
}

// The related documents and the milestone ride in the related_paths column next to the code paths, each as one entry
// starting with a marker and joined with a unit separator, so the table needs no new column.
const (
	sep          = "\x1f"
	docMarker    = "doc" + sep
	msMarker     = "milestone" + sep
	maxRelatedDo = 12
)

var (
	rawLinkRe   = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]*)[^)]*\)`)
	milestoneRe = regexp.MustCompile(`\bM\d+[a-z]?\b`)
	writtenUpRe = regexp.MustCompile(`(?i)\bwritten up (?:in|for)\b`)
	relationRe  = regexp.MustCompile(`(?i)^(?:relates? to|related to|see also|see)\b`)
	reasonRe    = regexp.MustCompile(`(?i)\bbecause\b|^not now\b|\bdeferred (?:until|till)\b|\b(?:the )?owner has not decided\b|\bnot decided (?:whether|if)\b|\bnot yet decided\b|^(?:blocked|waiting) (?:on|for|until)\b`)
)

// MilestoneID returns the milestone token ("M4b") a revisit condition names; "" when it names none.
func MilestoneID(revisit string) string { return milestoneRe.FindString(revisit) }

// linksOf returns the repository documents the raw Markdown text links to, resolved against the document at from.
func linksOf(raw, from string) []RelatedDoc {
	var out []RelatedDoc
	seen := map[string]bool{}
	for _, sent := range sentences(raw) {
		role := RoleRelatesTo
		if writtenUpRe.MatchString(sent) {
			role = RoleWrittenUpIn
		}
		for _, m := range rawLinkRe.FindAllStringSubmatch(sent, -1) {
			p, ok := repoPath(m[2], from)
			if !ok {
				continue
			}
			if seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, RelatedDoc{Path: p, Title: clean(m[1]), Role: role})
			if len(out) == maxRelatedDo {
				return out
			}
		}
	}
	return out
}

// repoPath resolves a link target against the document at from; false for a web link, an in-page link or a target
// outside the repository.
func repoPath(href, from string) (string, bool) {
	href = strings.TrimSpace(href)
	if i := strings.IndexAny(href, "#?"); i >= 0 {
		href = href[:i]
	}
	if href == "" || strings.Contains(href, "://") || strings.HasPrefix(href, "mailto:") {
		return "", false
	}
	lower := strings.ToLower(href)
	if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") {
		return "", false
	}
	var p string
	if strings.HasPrefix(href, "/") {
		p = path.Clean(strings.TrimPrefix(href, "/"))
	} else {
		p = path.Clean(path.Join(path.Dir(from), href))
	}
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}

// isLinkSentence reports whether a sentence only points at other documents ("Relates to X.", "Written up in X.").
func isLinkSentence(s string) bool {
	return relationRe.MatchString(s) || writtenUpRe.MatchString(s)
}

// EncodeRelated returns the related_paths entries for an idea's related documents and milestone.
func EncodeRelated(docs []RelatedDoc, ms *Milestone) []string {
	var out []string
	for _, d := range docs {
		out = append(out, docMarker+d.Role+sep+d.Path+sep+d.Title)
	}
	if ms != nil {
		out = append(out, msMarker+ms.ID+sep+ms.Path+sep+ms.Name)
	}
	return out
}

// DecodeRelated splits a related_paths column into the code paths, the related documents and the milestone.
func DecodeRelated(entries []string) (paths []string, docs []RelatedDoc, ms *Milestone) {
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e, docMarker):
			if f := strings.SplitN(e[len(docMarker):], sep, 3); len(f) == 3 {
				docs = append(docs, RelatedDoc{Role: f[0], Path: f[1], Title: f[2]})
			}
		case strings.HasPrefix(e, msMarker):
			if f := strings.SplitN(e[len(msMarker):], sep, 3); len(f) == 3 {
				ms = &Milestone{ID: f[0], Path: f[1], Name: f[2]}
			}
		default:
			paths = append(paths, e)
		}
	}
	return paths, docs, ms
}

var (
	msLineRe = regexp.MustCompile(`^\s*(?:[-*+]\s+)?(?:\[[ xX]\]\s+)?(?:\*\*|__)?(M\d+[a-z]?)\b[\s:.—–-]*(.*)$`)
	msHeadRe = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(?:\*\*)?(M\d+[a-z]?)\b[\s:.—–-]*(.*)$`)
)

// FindMilestones returns the milestones a plan's text names: a heading or a (bold) list item that starts with the id
// ("**M4b: Weather view: rain, ...**" is "M4b Weather view"). The first of an id wins.
func FindMilestones(text string) map[string]string {
	out := map[string]string{}
	for _, l := range splitLines(text) {
		m := msHeadRe.FindStringSubmatch(l)
		if m == nil {
			m = msLineRe.FindStringSubmatch(l)
		}
		if m == nil || out[m[1]] != "" {
			continue
		}
		rest := clean(m[2])
		if i := strings.IndexAny(rest, ":.;"); i >= 0 {
			rest = rest[:i]
		}
		rest = clip(strings.Trim(rest, " *_-—–"), 60)
		name := m[1]
		if rest != "" {
			name += " " + rest
		}
		out[m[1]] = name
	}
	return out
}
