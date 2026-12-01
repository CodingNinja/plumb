package attribution

import (
	"maps"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
)

// BurstMinDocs and BurstWindowSeconds are the §10.2 numbers: at least 3 documents inside 30 minutes.
const (
	BurstMinDocs       = 3
	BurstWindowSeconds = 30 * 60
)

// Created is one knowledge document's creation: where, by which agent kind, and when (Unix seconds).
type Created struct {
	Doc     core.DocUID
	Branch  string
	Agent   agentkind.Kind
	Created int64
}

// Burst is one detected burst. Members are ordered by creation time, then uid.
type Burst struct {
	Started, Ended int64
	Agent          agentkind.Kind
	Branch         string
	Members        []core.DocUID
}

// Bursts groups created documents into bursts, sorted by (Started, Branch, Agent). The rule is in
// decisions/m3b-07-bursts.md: per (branch, agent kind) with a non-empty agent kind, ordered by (time, uid), the
// earliest unassigned document anchors a window [t, t+30min] (inclusive); if the window holds >= 3 documents they
// all form one burst and the scan resumes after them, otherwise the anchor is left out and the next document anchors.
func Bursts(created []Created) []Burst {
	type key struct {
		branch string
		agent  agentkind.Kind
	}
	groups := map[key][]Created{}
	for _, c := range created {
		if c.Agent == "" {
			continue
		}
		k := key{c.Branch, c.Agent}
		groups[k] = append(groups[k], c)
	}
	var out []Burst
	for _, k := range slices.SortedFunc(maps.Keys(groups), func(a, b key) int {
		if c := strings.Compare(a.branch, b.branch); c != 0 {
			return c
		}
		return strings.Compare(string(a.agent), string(b.agent))
	}) {
		docs := groups[k]
		slices.SortFunc(docs, func(a, b Created) int {
			if a.Created != b.Created {
				return cmpInt(a.Created, b.Created)
			}
			return strings.Compare(a.Doc.String(), b.Doc.String())
		})
		for i := 0; i < len(docs); {
			j := i
			for j < len(docs) && docs[j].Created-docs[i].Created <= BurstWindowSeconds {
				j++
			}
			if j-i < BurstMinDocs {
				i++
				continue
			}
			b := Burst{Started: docs[i].Created, Ended: docs[j-1].Created, Agent: k.agent, Branch: k.branch}
			for _, d := range docs[i:j] {
				b.Members = append(b.Members, d.Doc)
			}
			out = append(out, b)
			i = j
		}
	}
	slices.SortFunc(out, func(a, b Burst) int {
		if a.Started != b.Started {
			return cmpInt(a.Started, b.Started)
		}
		if c := strings.Compare(a.Branch, b.Branch); c != 0 {
			return c
		}
		return strings.Compare(string(a.Agent), string(b.Agent))
	})
	return out
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
