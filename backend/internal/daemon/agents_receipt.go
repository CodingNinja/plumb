package daemon

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/proposals"
)

// The complete receipt (as-02, APP_DESIGN 12.8): documents created, updated and deleted (touches checked against
// git), the agent's own notes, documents read while they had open findings, whether the agent consulted Plumb, what
// it sent for review, what could not be verified, and the documentation gate (as-03 writes ledger.gate_results).

// artifactNames are the base-name patterns of the notes an agent leaves for itself rather than for people (the
// agent-style names of APP_DESIGN 12.8).
var artifactNames = []string{"*_ANALYSIS*", "*_SUMMARY*", "IMPLEMENTATION_*"}

// contextTools are the MCP tools that count as consulting Plumb before working (12.8: "did it consult get_context?").
var contextTools = []string{"get_context", "check_prior_decisions"}

// receiptRun is what one agents.sessions call shares between its receipts: the impact budget and the open findings
// of each repository, read at most once per call.
type receiptRun struct {
	budget int
	open   map[string]map[string]findings.PathFindings
}

func newReceiptRun() *receiptRun {
	return &receiptRun{budget: impactBudget, open: map[string]map[string]findings.PathFindings{}}
}

// sessionDir is the directory the session's paths are relative to: its worktree, else the repository's root. Empty
// when the repository is not registered.
func (d *Daemon) sessionDir(r *sessionRow) string {
	rt := d.runtimeOf(r.repoID)
	if rt == nil {
		return ""
	}
	return cmp.Or(r.worktree, rt.Record().RootPath)
}

// gitDiff is what the session's commits changed, HEAD before to HEAD after, as path -> status letter (A, M, D, T).
// ok is false when the two HEADs are not known or git cannot compare them (the repository or a commit is gone).
func (d *Daemon) gitDiff(ctx context.Context, r *sessionRow) (map[string]byte, bool) {
	if r.headBefore == "" || r.headAfter == "" {
		return nil, false
	}
	if r.headBefore == r.headAfter {
		return map[string]byte{}, true
	}
	dir := d.sessionDir(r)
	if dir == "" {
		return nil, false
	}
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "diff", "--name-status", "-z", "--no-renames", r.headBefore, r.headAfter).Output()
	if err != nil {
		return nil, false
	}
	changed := map[string]byte{}
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] != "" && parts[i+1] != "" {
			changed[parts[i+1]] = parts[i][0]
		}
	}
	return changed, true
}

// inTree reports which of paths existed at the session's starting commit: one git process. ok is false when the
// starting commit is not known or git cannot read it.
func (d *Daemon) inTree(ctx context.Context, r *sessionRow, paths []string) (map[string]bool, bool) {
	if r.headBefore == "" {
		return nil, false
	}
	dir := d.sessionDir(r)
	if dir == "" {
		return nil, false
	}
	found := map[string]bool{}
	if len(paths) == 0 {
		return found, true
	}
	args := append([]string{"-C", dir, "ls-tree", "-r", "--name-only", "-z", r.headBefore, "--"}, paths...)
	out, err := exec.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		return nil, false
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			found[p] = true
		}
	}
	return found, true
}

// docChanges sorts the documents the session changed into created, updated and deleted. Git decides where it can:
// a committed change by its status letter, an uncommitted one by whether the file was in the starting commit and is
// on disk now (the hooks report a Write over a new file as modified, and a delete through the shell not at all).
// Without git the hooks' own change kinds decide.
func (d *Daemon) docChanges(ctx context.Context, r *sessionRow, touches []touchRow, diff map[string]byte, rc *gen.AgentSessionReceipt) {
	type said struct{ created, deleted bool }
	var order []string
	hooks := map[string]*said{}
	for _, t := range touches {
		if !t.isDoc || t.change == "read" {
			continue
		}
		s := hooks[t.path]
		if s == nil {
			s = &said{}
			hooks[t.path] = s
			order = append(order, t.path)
		}
		s.created = s.created || t.change == "created"
		s.deleted = s.deleted || t.change == "deleted"
	}
	var committed []string
	for p := range diff {
		if hooks[p] == nil && docExt[strings.ToLower(filepath.Ext(p))] {
			committed = append(committed, p)
		}
	}
	slices.Sort(committed)
	order = append(order, committed...)
	var unseen []string // touched documents git's diff does not cover
	for _, p := range order {
		if _, ok := diff[p]; !ok {
			unseen = append(unseen, p)
		}
	}
	before, beforeOK := d.inTree(ctx, r, unseen)
	dir := d.sessionDir(r)
	for _, p := range order {
		var kind string
		if st, ok := diff[p]; ok {
			kind = map[byte]string{'A': "created", 'D': "deleted"}[st]
			if kind == "" {
				kind = "updated"
			}
		} else if beforeOK && dir != "" {
			_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p)))
			now := err == nil
			switch {
			case !before[p] && now:
				kind = "created"
			case before[p] && !now:
				kind = "deleted"
			case before[p] && now:
				kind = "updated"
			} // neither: written and removed again within the session
		} else {
			s := hooks[p]
			switch {
			case s.created && s.deleted:
			case s.created:
				kind = "created"
			case s.deleted:
				kind = "deleted"
			default:
				kind = "updated"
			}
		}
		switch kind {
		case "created":
			rc.DocsCreated = capAppend(rc.DocsCreated, p)
		case "updated":
			rc.DocsUpdated = capAppend(rc.DocsUpdated, p)
		case "deleted":
			rc.DocsDeleted = capAppend(rc.DocsDeleted, p)
		}
	}
}

// artifacts are the created documents with an agent-style name (12.8).
func artifacts(created []string) []string {
	var out []string
	for _, p := range created {
		base := path.Base(p)
		for _, pat := range artifactNames {
			if ok, _ := path.Match(pat, base); ok {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// consulted reports whether the session called one of the context tools, under any MCP server name
// (mcp__<server>__get_context) or bare.
func consulted(tools []gen.AgentMcpToolUse) bool {
	for _, u := range tools {
		name := u.Tool
		if i := strings.LastIndex(name, "__"); i >= 0 {
			name = name[i+2:]
		}
		if slices.Contains(contextTools, name) {
			return true
		}
	}
	return false
}

// readWithFindings lists the documents the session read that have open findings, in the order it read them. The
// findings are the default snapshot's open ones now, which for a receipt worked out at the session's end is what
// the agent read.
func (d *Daemon) readWithFindings(ctx context.Context, r *sessionRow, touches []touchRow, run *receiptRun) []gen.AgentDocReadFinding {
	var read []string
	for _, t := range touches {
		if t.isDoc && t.change == "read" {
			read = append(read, t.path)
		}
	}
	if len(read) == 0 {
		return nil
	}
	open, ok := run.open[r.repoID]
	if !ok {
		if rt := d.runtimeOf(r.repoID); rt != nil {
			var err error
			if open, err = findings.OpenByPath(ctx, d, rt); err != nil {
				d.log.DebugContext(ctx, "daemon: session receipt: open findings", "session", r.id, "err", err)
				open = nil
			}
		}
		run.open[r.repoID] = open
	}
	var out []gen.AgentDocReadFinding
	for _, p := range read {
		if f := open[p]; f.Open > 0 && len(out) < listCap {
			out = append(out, gen.AgentDocReadFinding{Path: p, OpenFindings: int64(f.Open), WorstSeverity: f.Worst})
		}
	}
	return out
}

// ledgerParts sets what the ledger says about the session: how it was detected, what it sent for review, what
// could not be verified and the gate. They are read on every call, also for a stored receipt, because a review or
// a gate result can be written after the receipt was stored.
func (d *Daemon) ledgerParts(ctx context.Context, r *sessionRow, rc *gen.AgentSessionReceipt) {
	rc.Detection, rc.Confidence = gen.AgentDetectionHooked, 1
	rc.DetectionReason = "The agent's own hooks reported this session, so Plumb saw every file it read and wrote."
	w, err := proposals.ForSession(ctx, d.files.Ledger(), r.repoID, r.id)
	if err != nil {
		d.log.WarnContext(ctx, "daemon: session receipt: submissions", "session", r.id, "err", err)
		w = &proposals.SessionWork{}
	}
	rc.Submissions = nil
	if len(w.Submissions) > 0 {
		rc.Submissions = w.Submissions
	}
	rc.CouldNotVerify = couldNotVerify(rc, w, d.sessionDir(r))
	rc.Gate = nil
	if r.ended > 0 {
		rc.Gate = d.gateOf(ctx, r)
	}
}

// couldNotVerify is what the agent's reports said it did not verify, then each document a report said was changed
// that neither the hooks nor git saw change ("Agent said it updated TRIM.md; TRIM.md is unchanged").
func couldNotVerify(rc *gen.AgentSessionReceipt, w *proposals.SessionWork, worktree string) []string {
	var out []string
	add := func(s string) {
		if len(out) < listCap && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, u := range w.Unverified {
		s := "Agent did not verify: " + strings.TrimSpace(u.Text)
		if u.Doc != "" {
			s += " (" + u.Doc + ")"
		}
		if u.Reason != "" {
			s += ". Why: " + strings.TrimSpace(u.Reason)
		}
		add(s)
	}
	changed := map[string]bool{}
	for _, l := range [][]string{rc.FilesWritten, rc.DocsCreated, rc.DocsUpdated, rc.DocsDeleted} {
		for _, p := range l {
			changed[p] = true
		}
	}
	if rc.GitCheck != nil {
		for _, p := range rc.GitCheck.CommittedNotSaid {
			changed[p] = true
		}
	}
	for _, p := range w.DocsTouched {
		rel := relToWorktree(p, worktree)
		if rel != "" && !changed[rel] {
			add(fmt.Sprintf("Agent said it updated %s; %s is unchanged.", rel, rel))
		}
	}
	return out
}

// relToWorktree is a path an agent wrote, repository-relative with forward slashes.
func relToWorktree(p, worktree string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) && worktree != "" {
		if rel, err := filepath.Rel(worktree, p); err == nil && !strings.HasPrefix(rel, "..") {
			p = rel
		}
	}
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "./")
}

// gateItem is one ledger.gate_results.impacted_docs entry (decisions/as-02-gate-results-read.md).
type gateItem struct {
	DocID    string   `json:"doc_id"`
	Path     string   `json:"path"`
	ViaPaths []string `json:"via_paths"`
}

// gateOf is the session's newest documentation gate result; not_checked when the gate has not run for it.
func (d *Daemon) gateOf(ctx context.Context, r *sessionRow) *gen.DocGate {
	notChecked := &gen.DocGate{Status: gen.DocGateStatusNotChecked, Docs: []gen.DocGateDoc{},
		Message: "Plumb hasn't checked yet whether this session's changes need any documents updated."}
	var status, impacted string
	var ack sql.NullString
	err := d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT status, impacted_docs, ack_reason FROM gate_results
		WHERE session_id = ? AND repo_id = ? ORDER BY at DESC, id DESC LIMIT 1`, r.id, r.repoID).Scan(&status, &impacted, &ack)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			d.log.WarnContext(ctx, "daemon: session receipt: gate", "session", r.id, "err", err)
		}
		return notChecked
	}
	switch status {
	case "pass", "info":
		return &gen.DocGate{Status: gen.DocGateStatusPass, Docs: []gen.DocGateDoc{},
			Message: "No documents need updating after this session's changes."}
	case "acknowledged":
		msg := "Someone marked this session's changes as not needing document updates."
		if s := strings.TrimSpace(ack.String); s != "" {
			msg = "Someone marked this session's changes as not needing document updates: " + s
		}
		return &gen.DocGate{Status: gen.DocGateStatusPass, Docs: []gen.DocGateDoc{}, Message: msg}
	case "warn", "blocked_once":
	default:
		return notChecked
	}
	var items []gateItem
	_ = json.Unmarshal([]byte(impacted), &items) // an unreadable list still warns, with no documents named
	g := &gen.DocGate{Status: gen.DocGateStatusWarn, Docs: []gen.DocGateDoc{}}
	for _, it := range items {
		p := cmp.Or(it.Path, it.DocID)
		if p == "" || len(g.Docs) == listCap {
			continue
		}
		g.Docs = append(g.Docs, gen.DocGateDoc{Path: p, Reason: gateReason(it.ViaPaths)})
	}
	switch n := len(g.Docs); n {
	case 0:
		g.Message = "This session's changes may leave some documents out of date."
	case 1:
		g.Message = "This session changed code that " + g.Docs[0].Path + " describes, without updating it."
	default:
		g.Message = fmt.Sprintf("This session changed code that %d documents describe, without updating them.", n)
	}
	return g
}

// gateReason says why a document needs a look, from the changed files that lead to it.
func gateReason(via []string) string {
	switch len(via) {
	case 0:
		return "describes code this session changed"
	case 1:
		return "describes " + via[0] + ", which this session changed"
	case 2:
		return "describes " + via[0] + " and " + via[1] + ", which this session changed"
	default:
		return fmt.Sprintf("describes %s and %d other files this session changed", via[0], len(via)-1)
	}
}
