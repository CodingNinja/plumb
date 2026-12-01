package daemon

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/infra"
)

// Sessions seen from MCP (as-04, APP_DESIGN 12.8). An agent with no hooks still calls Plumb's MCP tools; the bridge
// forwards the client's name and the tool in each call's _meta.mcp, and the daemon keeps one session per client and
// repository (id mcp_<uuid>, detection mcp, confidence 0.8). It ends after mcpIdle with no call. A hooked session
// that covers the same time absorbs it: the hooks already saw those calls, so counting them twice would be noise.

const (
	// mcpIdle is how long a client may go without a call before its session is over.
	mcpIdle = 15 * time.Minute
	// mcpConfidence is the confidence of a session that only MCP calls show.
	mcpConfidence = 0.8
	// absorbSlack lets a hooked session that started or ended a moment either side of the calls still absorb them.
	absorbSlack = time.Minute
)

// mcpMu serialises finding-or-opening an mcp session, so two quick calls make one session.
var mcpMu sync.Mutex

// mcpCallMeta is what a call carries: the repository and the bridge's _meta.mcp.
type mcpCallMeta struct {
	RepoPath string `json:"repo_path"`
	RepoID   string `json:"repo_id"`
	Meta     struct {
		MCP struct {
			Tool          string `json:"tool"`
			Client        string `json:"client"`
			ClientVersion string `json:"client_version"`
		} `json:"mcp"`
	} `json:"_meta"`
}

// ObserveAgentCall implements kit.AgentCallObserver: a successful call by the MCP bridge opens or extends the
// client's session in the repository the call was about.
func (d *Daemon) ObserveAgentCall(ctx context.Context, p *gen.Principal, method string, params jsontext.Value) {
	var m mcpCallMeta
	if json.Unmarshal(params, &m) != nil {
		return
	}
	tool := m.Meta.MCP.Tool
	if tool == "" {
		tool = method
	}
	client := strings.TrimSpace(m.Meta.MCP.Client)
	if err := d.noteMCPCall(ctx, p.SubjectID, client, tool, &m); err != nil {
		d.log.WarnContext(ctx, "daemon: mcp session", "err", err)
	}
}

func (d *Daemon) noteMCPCall(ctx context.Context, principal, client, tool string, m *mcpCallMeta) error {
	var root spoolRoot
	found := false
	roots := d.spoolRoots(ctx)
	if m.RepoPath != "" {
		root, found = rootOf(roots, filepath.Clean(m.RepoPath))
	} else if m.RepoID != "" {
		for _, r := range roots {
			if r.repo.String() == m.RepoID {
				root, found = r, true
				break
			}
		}
	}
	if !found {
		return nil
	}
	repoID := root.repo.String()
	agent := mcpAgent(client)
	now := d.clk.Now().UnixMilli()

	mcpMu.Lock()
	defer mcpMu.Unlock()
	if agent == agentClaudeCode && d.hookedLive(ctx, repoID, now) {
		return nil // its hooks report this session; the call is in the hooks' events
	}
	id, err := d.openMCPSession(ctx, repoID, client, now)
	if err != nil {
		return err
	}
	if id == "" {
		id = "mcp_" + d.ids.New().String()
		err := d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
			_, err := tx.Exec(`INSERT INTO agent_sessions(id, repo_id, worktree_path, branch, agent, detection, confidence, detection_rule, client_name, started_at)
 VALUES (?, ?, ?, ?, ?, 'mcp', ?, ?, ?, ?)`, id, repoID, nullStr(root.path), nullStr(root.branch), agent, mcpConfidence,
				"MCP calls from "+nameOr(client), nullStr(client), now)
			return err
		})
		if err != nil {
			return err
		}
	}
	return d.files.Activity().Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO agent_events(id, session_id, at, kind, tool, principal_id) VALUES (?, ?, ?, 'mcp_call', ?, ?)`,
			d.ids.New().String(), id, now, tool, nullStr(principal))
		return err
	})
}

func nameOr(client string) string {
	if client == "" {
		return "an unnamed MCP client"
	}
	return client
}

// mcpAgent maps an MCP clientInfo.name to an agent kind.
func mcpAgent(client string) string {
	if k, ok := agentkind.Parse(client); ok {
		return k.String()
	}
	l := strings.ToLower(client)
	for _, k := range []agentkind.Kind{agentkind.ClaudeCode, agentkind.Codex, agentkind.Cursor, agentkind.Copilot, agentkind.Gemini} {
		if strings.Contains(l, strings.Split(k.String(), "-")[0]) {
			return k.String()
		}
	}
	return agentkind.Unknown.String()
}

// hookedLive reports whether a hooked session of the repository covers now.
func (d *Daemon) hookedLive(ctx context.Context, repoID string, now int64) bool {
	var one int
	err := d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT 1 FROM agent_sessions WHERE detection = 'hooked' AND repo_id = ?
 AND started_at <= ? AND (ended_at IS NULL OR ended_at >= ?) LIMIT 1`, repoID, now, now-absorbSlack.Milliseconds()).Scan(&one)
	return err == nil
}

// lastMCPCall is the time of the session's newest call, or fallback when it has none.
func (d *Daemon) lastMCPCall(ctx context.Context, id string, fallback int64) int64 {
	var l *int64
	if err := d.files.Activity().Readers().QueryRowContext(ctx, `SELECT MAX(at) FROM agent_events WHERE session_id = ?`, id).Scan(&l); err == nil && l != nil {
		return max(fallback, *l)
	}
	return fallback
}

// openMCPSession returns the client's live session in the repository, ending it first (and returning "") when it
// has been idle for mcpIdle.
func (d *Daemon) openMCPSession(ctx context.Context, repoID, client string, now int64) (string, error) {
	var id string
	var started int64
	err := d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT id, started_at FROM agent_sessions WHERE detection = 'mcp' AND repo_id = ?
 AND COALESCE(client_name,'') = ? AND ended_at IS NULL ORDER BY started_at DESC LIMIT 1`, repoID, client).Scan(&id, &started)
	if err != nil {
		return "", nil //nolint:nilerr // no live session
	}
	last := d.lastMCPCall(ctx, id, started)
	if now-last < mcpIdle.Milliseconds() {
		return id, nil
	}
	return "", d.endMCP(ctx, id, last)
}

func (d *Daemon) endMCP(ctx context.Context, id string, at int64) error {
	return d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`UPDATE agent_sessions SET ended_at = ?, end_reason = 'idle' WHERE id = ? AND ended_at IS NULL`, at, id)
		return err
	})
}

// settleMCPSessions runs before sessions are listed, once the hook spool has been read: a Claude Code session whose
// hooks cover the same time absorbs it, and one idle for mcpIdle is ended at its last call.
func (d *Daemon) settleMCPSessions(ctx context.Context) {
	mcpMu.Lock()
	defer mcpMu.Unlock()
	rs, err := d.files.Ledger().Readers().QueryContext(ctx, `SELECT id, repo_id, agent, started_at, COALESCE(ended_at,0) FROM agent_sessions WHERE detection = 'mcp'`)
	if err != nil {
		return
	}
	type row struct {
		id, repo, agent string
		started, ended  int64
	}
	var all []row
	for rs.Next() {
		var r row
		if rs.Scan(&r.id, &r.repo, &r.agent, &r.started, &r.ended) == nil {
			all = append(all, r)
		}
	}
	_ = rs.Close()
	now := d.clk.Now().UnixMilli()
	slack := absorbSlack.Milliseconds()
	for _, r := range all {
		last := d.lastMCPCall(ctx, r.id, r.started)
		if r.agent == agentClaudeCode {
			var one int
			err := d.files.Ledger().Readers().QueryRowContext(ctx, `SELECT 1 FROM agent_sessions WHERE detection = 'hooked' AND repo_id = ?
 AND started_at <= ? AND (ended_at IS NULL OR ended_at >= ?) LIMIT 1`, r.repo, last+slack, r.started-slack).Scan(&one)
			if err == nil {
				_ = d.files.Ledger().Update(ctx, func(tx *infra.Tx) error {
					_, err := tx.Exec(`DELETE FROM agent_sessions WHERE id = ? AND detection = 'mcp'`, r.id)
					return err
				})
				_ = d.files.Activity().Update(ctx, func(tx *infra.Tx) error {
					_, err := tx.Exec(`DELETE FROM agent_events WHERE session_id = ?`, r.id)
					return err
				})
				continue
			}
		}
		if r.ended == 0 && now-last >= mcpIdle.Milliseconds() {
			_ = d.endMCP(ctx, r.id, last)
		}
	}
}

// sessionParts is ledgerParts, with what an MCP-detected session says about how it was seen.
func (d *Daemon) sessionParts(ctx context.Context, r *sessionRow, rc *gen.AgentSessionReceipt) {
	d.ledgerParts(ctx, r, rc)
	d.inferredParts(ctx, r, rc) // as-05: inferred sessions say why Plumb thinks an agent did the work
	if r.detection != "mcp" {
		return
	}
	rc.Detection, rc.Confidence = gen.AgentDetectionMCP, r.confidence
	rc.DetectionReason = "This agent has no hooks set up, so Plumb only saw the tools it called through MCP. It cannot say which files the agent read or changed."
}
