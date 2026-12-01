package findings

import (
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/protocol/gen"
)

// receiptKeyPrefix starts the Today item key of a session receipt ("session:<session id>").
const receiptKeyPrefix = attention.KindSession + ":"

// receiptDoc is what Today knows about a document a session touched: its stable id and the Today item about it.
type receiptDoc struct {
	uid     string
	itemKey string
}

// agentLabel is an agent's name as a person reads it ("claude-code" is "Claude Code").
func agentLabel(agent string) string {
	words := strings.FieldsFunc(agent, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	if len(words) == 0 {
		return "An agent"
	}
	return strings.Join(words, " ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// changedDocs is the documents a session created, updated and deleted. A receipt that predates the split (only
// docs_written) counts its writes as changes.
func changedDocs(rc *gen.AgentSessionReceipt) (created, updated, deleted []string) {
	created, updated, deleted = rc.DocsCreated, rc.DocsUpdated, rc.DocsDeleted
	if len(created)+len(updated)+len(deleted) == 0 {
		updated = rc.DocsWritten
	}
	return created, updated, deleted
}

// receiptTitle is the card's one line: "Claude Code finished: 2 documents changed, 1 left out of date". The
// out-of-date part appears only when Plumb actually checked.
func receiptTitle(rc *gen.AgentSessionReceipt, changed int) string {
	t := fmt.Sprintf("%s finished: %s changed", agentLabel(rc.Agent), plural(changed, "document", "documents"))
	if rc.ImpactChecked && len(rc.DocsToUpdate) > 0 {
		t += ", " + plural(len(rc.DocsToUpdate), "left out of date", "left out of date")
	}
	return t
}

// sessionGate maps the agents receipt's documentation gate to the card's. A gate that could not run has no card
// gate; its sentence goes to "could not verify" instead, so the card never says "all clear" it did not check.
func sessionGate(g *gen.DocGate) (*gen.SessionGate, string) {
	if g == nil {
		return nil, ""
	}
	switch g.Status {
	case gen.DocGateStatusPass:
		return &gen.SessionGate{Result: gen.GateResultPass, Summary: g.Message}, ""
	case gen.DocGateStatusWarn:
		return &gen.SessionGate{Result: gen.GateResultWarn, Summary: g.Message}, ""
	case gen.DocGateStatusNotChecked:
		return nil, g.Message
	}
	return nil, ""
}

// receiptItem is the Today card of one finished session. docs says which Today item each document has.
func receiptItem(rc *gen.AgentSessionReceipt, repoID, repoName string, docs map[string]receiptDoc) gen.TodayItem {
	created, updated, deleted := changedDocs(rc)
	artifacts := map[string]bool{}
	for _, a := range rc.Artifacts {
		artifacts[a] = true
	}
	var entries []gen.ReceiptEntry
	add := func(paths []string, change gen.ReceiptChange) {
		for _, p := range paths {
			d, ok := docs[p]
			if !ok || d.uid == "" {
				d.uid = p // no stored document yet: the path stands in as its id
			}
			e := gen.ReceiptEntry{
				Change: change, Doc: gen.DocRef{DocUID: d.uid, Path: p}, SessionArtifact: artifacts[p], Facts: []gen.ChangeFact{},
			}
			if d.itemKey != "" {
				e.ItemID = makeID(repoID, d.itemKey)
			}
			entries = append(entries, e)
		}
	}
	add(created, gen.ReceiptChangeNew)
	add(updated, gen.ReceiptChangeChanged)
	add(deleted, gen.ReceiptChangeDeleted)
	if len(entries) > 200 {
		entries = entries[:200]
	}

	stale := make([]gen.StaleRead, 0, len(rc.DocsReadWithFindings))
	for _, d := range rc.DocsReadWithFindings {
		ref := gen.DocRef{DocUID: cmpUID(docs, d.Path), Path: d.Path}
		stale = append(stale, gen.StaleRead{Doc: ref, Reason: "had " + plural(int(d.OpenFindings), "open problem", "open problems") + " when it was read"})
	}
	gate, unchecked := sessionGate(rc.Gate)
	verify := append([]string{}, rc.CouldNotVerify...)
	if unchecked != "" {
		verify = append(verify, unchecked)
	}
	if len(verify) > 50 {
		verify = verify[:50]
	}

	r := &gen.SessionReceipt{
		SessionID: rc.SessionID, Agent: agentLabel(rc.Agent), Branch: rc.Branch, Worktree: rc.Worktree,
		StartedAt: rc.StartedAt.UTC(), EndedAt: rc.EndedAt.UTC(),
		DocsAdded: int64(len(created)), DocsChanged: int64(len(updated) + len(deleted)),
		DocsRead: int64(len(rc.DocsRead)), StaleReadCount: int64(len(stale)),
		Entries: entries, StaleReads: stale, CouldNotVerify: verify, Gate: gate,
	}
	item := gen.TodayItem{
		ItemID: makeID(repoID, receiptKeyPrefix+rc.SessionID), Kind: gen.TodayItemKindSessionReceipt,
		RepoID: repoID, RepoName: repoName, Title: receiptTitle(rc, len(created)+len(updated)+len(deleted)),
		CreatedAt: rc.EndedAt.UTC(), Unread: true, Receipt: r,
		Actor:    &gen.ActorInfo{Kind: gen.ActorKindAgent, Name: agentLabel(rc.Agent)},
		Evidence: []gen.EvidenceLine{}, Peeks: []gen.PeekExcerpt{},
		QuickActions: []gen.TodayAction{gen.TodayActionMarkSessionReviewed},
	}
	if rc.ImpactChecked && len(rc.DocsToUpdate) > 0 {
		item.Severity = gen.SeverityMedium
	}
	return item
}

func cmpUID(docs map[string]receiptDoc, path string) string {
	if d, ok := docs[path]; ok && d.uid != "" {
		return d.uid
	}
	return path
}

// receiptWindow is how long a finished session stays on Today.
const receiptWindow = 14 * 24 * time.Hour
