package shell

import (
	"context"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's code folder holds six repositories (APP_DESIGN 4.5.1): one with two extra working copies and already
// added, one with no git. repos.scan answers from this fixed list; nothing on disk is read.
var demoScanRepos = []gen.RepoScanRepo{
	{Path: "~/code/telltale", Name: "telltale", DocCount: 212, SourceFileCount: 640, Branch: "main", Worktrees: 2, HasGit: true, AlreadyAdded: true},
	{Path: "~/code/helm-ios", Name: "helm-ios", DocCount: 64, SourceFileCount: 410, Branch: "main", HasGit: true},
	{Path: "~/code/edge-proxy", Name: "edge-proxy", DocCount: 38, SourceFileCount: 175, Branch: "main", HasGit: true},
	{Path: "~/code/field-guide", Name: "field-guide", DocCount: 120, SourceFileCount: 12, Branch: "main", HasGit: true},
	{Path: "~/code/firmware-tools", Name: "firmware-tools", DocCount: 21, SourceFileCount: 96, Branch: "develop", HasGit: true, NetworkVolume: true},
	{Path: "~/code/notes-archive", Name: "notes-archive", DocCount: 47, SourceFileCount: 0},
}

// ReposScan implements gen.ShellHandlers: the demo's code folder answers its six repositories, one of them by path,
// anything else is a folder with no repository in it.
func (h *handlers) ReposScan(_ context.Context, _ *gen.Principal, p *gen.ReposScanParams) (*gen.RepoScanResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	res := &gen.RepoScanResult{
		Path: p.Path, Outcome: gen.RepoScanOutcomeNotARepository, Repos: []gen.RepoScanRepo{}, Truncated: false,
		Git:  gen.RepoScanGit{State: gen.RepoScanGitStateOk, Version: "2.47.1"},
		Meta: a.meta(""),
	}
	path := strings.TrimRight(p.Path, "/")
	switch {
	case path == "~/code" || strings.HasSuffix(path, "/code"):
		res.Outcome = gen.RepoScanOutcomeFolderOfRepositories
		res.Repos = append(res.Repos, demoScanRepos...)
		res.SkippedCount = 14
	default:
		for _, r := range demoScanRepos {
			if r.Path == path || strings.HasSuffix(path, "/code/"+r.Name) {
				res.Outcome = gen.RepoScanOutcomeRepository
				res.Repos = append(res.Repos, r)
			}
		}
	}
	return res, nil
}

// ReposBriefing implements gen.ShellHandlers: the first look at a demo repository, shaped by how far its index is.
func (h *handlers) ReposBriefing(_ context.Context, _ *gen.Principal, p *gen.ReposBriefingParams) (*gen.RepoBriefing, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	b := &gen.RepoBriefing{
		State: gen.RepoBriefingStateReady, AsOf: a.now(), Snapshot: "snap_" + strings.TrimPrefix(r.ID, "r_") + "_1",
		DocsFound: int64(r.DocCount), Strata: []gen.RepoBriefingStratum{}, Systems: []gen.RepoBriefingSystem{},
		ReadFirst: []gen.RepoBriefingReadFirst{}, ActiveWork: []gen.RepoBriefingLine{}, ThinSpots: []gen.RepoBriefingLine{},
		EntryPoints: []string{}, Notes: []string{},
		Abandoned: gen.RepoBriefingAbandoned{Sample: []string{}}, Meta: a.meta(r.ID),
	}
	switch {
	case r.IndexState == world.IndexEmpty:
		b.State = gen.RepoBriefingStateEmpty
		b.Notes = append(b.Notes, "This repository has no documents yet, so there is nothing to brief on. Add a README and Plumb will pick it up.")
		return b, nil
	case r.IndexState == world.IndexIndexing:
		b.State = gen.RepoBriefingStateScanning
		b.Notes = append(b.Notes, "Plumb is still reading this repository. The briefing fills in as it goes.")
		return b, nil
	case r.Shallow != nil:
		b.State = gen.RepoBriefingStatePartial
		b.Notes = append(b.Notes, "Only recent history was copied to this Mac, so decisions and older work may be missing.")
	}
	b.Aha = &gen.RepoBriefingAha{
		Template: "stale_references", Headline: "Your agent instruction files reference 9 things that no longer exist.",
		Detail:       "Agents that read them may follow instructions that no longer match the code. Open them to fix or retire each one.",
		Examples:     []string{"CLAUDE.md mentions scripts/build-all.sh", "docs/agents.md mentions the old /v1/sync endpoint"},
		FindingScope: "agent_instructions",
	}
	b.Purpose = &gen.RepoBriefingPurpose{Quote: r.Description, SourcePath: "README.md"}
	if r.Description == "" {
		b.Purpose = nil
	}
	b.Strata = []gen.RepoBriefingStratum{
		{Intent: "How-to guides", Count: 41}, {Intent: "Plans and specs", Count: 27}, {Intent: "Decisions", Count: 12}, {Intent: "Notes", Count: 9},
	}
	b.Systems = []gen.RepoBriefingSystem{
		{Name: "Sync", Docs: 14, Code: 62, SourceOfTruth: "docs/sync.md", Freshness: "mostly out of date"},
		{Name: "Billing", Docs: 6, Code: 48, Freshness: "mostly current"},
	}
	b.ReadFirst = []gen.RepoBriefingReadFirst{
		{Path: "README.md", Reason: "It says what this project is for.", Minutes: 3},
		{Path: "docs/architecture.md", Reason: "It explains how the parts fit together.", Minutes: 12},
	}
	b.Decisions = gen.RepoBriefingDecisions{Total: 12, Adrs: 8, Trailers: 3, AgentRegistered: 1}
	b.ActiveWork = []gen.RepoBriefingLine{{Title: "Sync rewrite", Detail: "Three documents changed in the last week."}}
	b.ThinSpots = []gen.RepoBriefingLine{{Title: "Billing", Detail: "48 code files and only 6 documents."}}
	b.Abandoned = gen.RepoBriefingAbandoned{Count: 5, Sample: []string{"docs/old-plan.md", "notes/2023-ideas.md"}}
	b.EntryPoints = []string{"README.md", "docs/architecture.md"}
	return b, nil
}

// ReposIntegrations implements gen.ShellHandlers: the four kinds of connection and the facts about the index.
func (h *handlers) ReposIntegrations(_ context.Context, _ *gen.Principal, p *gen.ReposIntegrationsParams) (*gen.RepoIntegrations, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	return &gen.RepoIntegrations{
		Items: []gen.RepoIntegrationItem{
			{ID: "hook-claude", Kind: gen.RepoIntegrationKindHook, Title: "Tells Plumb when an agent starts or stops", Where: ".claude/settings.json", Status: "Working.", InstalledByPlumb: true, Removable: true},
			{ID: "mcp-plumb", Kind: gen.RepoIntegrationKindMCP, Title: "Lets agents ask Plumb about this repository", Where: ".mcp.json", Status: "Working.", InstalledByPlumb: true, Removable: true},
			{ID: "cli-plumb", Kind: gen.RepoIntegrationKindCli, Title: "The plumb command in Terminal", Where: "~/.local/bin/plumb", Status: "Installed.", Removable: false},
			{ID: "pre-push", Kind: gen.RepoIntegrationKindPrePush, Title: "Checks documents before a push", Where: ".git/hooks/pre-push", Status: "Added by someone else; Plumb leaves it alone.", Removable: false},
		},
		Index: gen.RepoIndexFacts{
			Snapshots: int64(r.DocCount) * 3, SizeBytes: int64(r.DocCount) * 48 << 10, LastReconciledAt: r.LastSnapshot.UTC(),
			AsOf: a.meta(r.ID).IndexedAt, LedgerHash: "9f3a1c7e",
		},
		Meta: a.meta(r.ID),
	}, nil
}

// ReposRemoveIntegration implements gen.ShellHandlers: the demo shows what would go and does not keep the removal.
func (h *handlers) ReposRemoveIntegration(_ context.Context, _ *gen.Principal, p *gen.ReposRemoveIntegrationParams) (*gen.RepoRemoveIntegrationResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	var file, line string
	switch p.ItemID {
	case "hook-claude":
		file, line = ".claude/settings.json", `"hooks": { "Stop": "plumb hook stop" }`
	case "mcp-plumb":
		file, line = ".mcp.json", `"plumb": { "command": "plumb", "args": ["mcp"] }`
	default:
		return nil, notFound("integration", p.ItemID)
	}
	return &gen.RepoRemoveIntegrationResult{Removed: !p.Preview, DiffPreview: "--- " + file + "\n+++ " + file + "\n- " + line + "\n"}, nil
}
