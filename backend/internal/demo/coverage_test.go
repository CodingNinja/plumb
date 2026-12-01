package demo

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

type validator interface{ Validate() error }

// coverageAreas are the areas M6a serves in demo mode: every catalogue op and topic of these areas must be bound.
var coverageAreas = []gen.Area{gen.AreaShell, gen.AreaReader, gen.AreaDemo}

// coverageWorld is what the coverage calls take their params from: the first repo, its first doc and first
// finding, the first claim of the world, and the ids that earlier calls in the run produce.
type coverageWorld struct {
	w       *world.World
	repo    world.Repo
	doc     world.Doc
	finding world.Finding
	claim   world.Claim
	scope   map[string]any
	keys    int
	// judgment is the id of a judgment the prelude recorded, for judgments.undo.
	judgment string
	// item is the first needs-you Today item of the repo, for today.ack.
	item string
	// commit and deps are the verify proposal's head commit and its default-checked dependencies.
	commit string
	deps   []string
	// previewSHA reads annotations.exportPreview's proposed_sha256 just before annotations.export (an earlier
	// judgment in the run changes the file, and export refuses a stale preview); rule is the first scope rule of
	// annotations.list, for annotations.revoke.
	previewSHA func() string
	rule       string
	// transcript is the first repo's imported transcript (the world's), for sessions.review, and lastTurn its last
	// turn (the agent's answer), for sessions.why.
	transcript string
	lastTurn   int64
}

// params returns the params of method, or false when the coverage test has no params for it.
func (c *coverageWorld) params(method string) (map[string]any, bool) {
	meta := func() map[string]any {
		c.keys++
		return map[string]any{"idempotency_key": fmt.Sprintf("coverage-%d", c.keys)}
	}
	docParams := func() map[string]any {
		return map[string]any{"scope": c.scope, "doc_uid": c.doc.ID}
	}
	switch method {
	case gen.MethodReposList, gen.MethodIndexActivity:
		return map[string]any{}, true
	case gen.MethodTodayGet:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodReposSummary, gen.MethodDocumentsList, gen.MethodTimelineList:
		return map[string]any{"scope": c.scope}, true
	case gen.MethodReposSetWatching:
		return map[string]any{"repo_id": c.repo.ID, "paused": false, "_meta": meta()}, true
	case gen.MethodReposReconcile, gen.MethodReposUpgradeIndex:
		return map[string]any{"repo_id": c.repo.ID, "_meta": meta()}, true
	case gen.MethodScopesList:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodSettingsSchema, gen.MethodRulesCatalog:
		return map[string]any{}, true
	case gen.MethodSettingsGet:
		return map[string]any{"scope": "repo", "repo_id": c.repo.ID}, true
	case gen.MethodSettingsUpdate:
		return map[string]any{"scope": "repo", "repo_id": c.repo.ID, "changes": []any{
			map[string]any{"key": "index.worktrees", "value": map[string]any{"kind": "enum", "string": "all"}},
		}, "_meta": meta()}, true
	case gen.MethodScopesIndex:
		return map[string]any{"scope": map[string]any{"repo_id": c.repo.ID, "kind": "branch", "name": "feature"}, "_meta": meta()}, true
	case gen.MethodReposRemove:
		return map[string]any{"repo_id": c.repo.ID, "_meta": meta()}, true
	case gen.MethodReposUpdate:
		return map[string]any{"repo_id": c.repo.ID, "name": "Renamed", "_meta": meta()}, true
	case gen.MethodReposScan:
		return map[string]any{"path": "~/code"}, true
	case gen.MethodReposBriefing, gen.MethodReposIntegrations:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodReposRemoveIntegration:
		return map[string]any{"repo_id": c.repo.ID, "item_id": "hook-claude", "preview": true, "_meta": meta()}, true
	case gen.MethodReposAdd:
		return map[string]any{"path": "/tmp/demo", "_meta": meta()}, true
	case gen.MethodAgentsSessions:
		return map[string]any{"repo_id": c.repo.ID, "limit": 20}, true
	case gen.MethodFilesPage:
		return map[string]any{"scope": c.scope, "path": "README.md"}, true
	case gen.MethodFoldersList:
		return map[string]any{"scope": c.scope, "path": ""}, true
	case gen.MethodLinksSuggest:
		return map[string]any{"scope": c.scope, "doc_uid": c.doc.ID, "target": "package.json"}, true
	case gen.MethodTodayList:
		return map[string]any{"repo_id": c.repo.ID, "section": "needs_you", "limit": 50}, true
	case gen.MethodTodayAck:
		return map[string]any{"item_ids": []string{c.item}, "mode": "snooze", "_meta": meta()}, true
	case gen.MethodFindingsList:
		return map[string]any{"scope": c.scope, "limit": 50}, true
	case gen.MethodFindingsGet:
		return map[string]any{"finding_id": c.finding.ID}, true
	case gen.MethodFindingsSetState:
		return map[string]any{"finding_ids": []string{c.finding.ID}, "state": "dismissed", "extent": "item", "_meta": meta()}, true
	case gen.MethodJudgmentsUndo:
		return map[string]any{"judgment_id": c.judgment, "_meta": meta()}, true
	case gen.MethodDocumentsGet, gen.MethodDocumentsHistory, gen.MethodDocumentsVerification, gen.MethodDocumentsImplementation:
		return docParams(), true
	case gen.MethodDocumentsChangeReport, gen.MethodDocumentsDiff:
		p := docParams()
		p["from_commit"] = c.commit
		return p, true
	case gen.MethodDocumentsVersionAt:
		p := docParams()
		p["commit"] = c.commit
		return p, true
	case gen.MethodDocumentsRender:
		p := docParams()
		p["limit"] = 400
		return p, true
	case gen.MethodDocumentsSource:
		p := docParams()
		p["limit"] = 2000
		return p, true
	case gen.MethodDocumentsOverlays:
		return docParams(), true
	case gen.MethodDocumentsSectionDiff:
		p := docParams()
		p["base"] = "verified"
		return p, true
	case gen.MethodDocumentsConnections:
		p := docParams()
		p["direction"] = "both"
		return p, true
	case gen.MethodDocumentsVerify:
		return map[string]any{"doc_uid": c.doc.ID, "commit": c.commit, "dependency_ids": c.deps, "note": "coverage", "_meta": meta()}, true
	case gen.MethodDocumentsAnnotate:
		return map[string]any{"doc_uid": c.doc.ID, "action": "keep_classification", "_meta": meta()}, true
	case gen.MethodClaimsGet:
		return map[string]any{"claim_id": c.claim.ID}, true
	case gen.MethodCodePeek:
		return map[string]any{"scope": c.scope, "path": c.doc.Path}, true
	case gen.MethodRefutationsRecord:
		return map[string]any{
			"repo_id": c.repo.ID, "subject": c.claim.Subject, "predicate": c.claim.Predicate, "object": c.claim.Object,
			"reason": "coverage", "claim_id": c.claim.ID, "_meta": meta(),
		}, true
	case gen.MethodAnnotationsStatus, gen.MethodAnnotationsExportPreview, gen.MethodAnnotationsList:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodAnnotationsExport:
		return map[string]any{"repo_id": c.repo.ID, "proposed_sha256": c.previewSHA(), "_meta": meta()}, true
	case gen.MethodAnnotationsRevoke:
		return map[string]any{"repo_id": c.repo.ID, "kind": "rule", "id": c.rule, "_meta": meta()}, true
	case gen.MethodLedgerExport:
		return map[string]any{"path": "/tmp/plumb-coverage-ledger.jsonl", "overwrite": true, "_meta": meta()}, true
	case gen.MethodLedgerImport:
		return map[string]any{"path": "/tmp/plumb-coverage-ledger.jsonl", "dry_run": true, "_meta": meta()}, true
	case gen.MethodSessionsImport:
		return map[string]any{"repo_id": c.repo.ID, "path": "/tmp/plumb-coverage-session.jsonl", "keep_copy": false, "_meta": meta()}, true
	case gen.MethodSessionsTranscripts, gen.MethodSessionsDiscover:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodSessionsReview:
		return map[string]any{"transcript_id": c.transcript}, true
	case gen.MethodSessionsWhy:
		return map[string]any{"transcript_id": c.transcript, "turn": c.lastTurn}, true
	case gen.MethodIndexStats:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodIndexDump:
		return map[string]any{"repo_id": c.repo.ID, "limit": 50}, true
	case gen.MethodIndexPrioritise:
		return map[string]any{"repo_id": c.repo.ID, "path": c.doc.Path, "_meta": meta()}, true
	case gen.MethodPrivacyEgress, gen.MethodServiceInfo:
		return map[string]any{"days": 7}, true
	case gen.MethodPrivacyDeleteActivity:
		return map[string]any{"_meta": meta()}, true
	case gen.MethodServiceReset:
		return map[string]any{"also_delete_judgments": false, "_meta": meta()}, true
	case gen.MethodDemoChangeFile:
		return map[string]any{"repo_id": c.repo.ID, "path": c.doc.Path, "_meta": meta()}, true
	case gen.MethodDemoReset:
		return map[string]any{"_meta": meta()}, true
	case gen.MethodAiWorkerRegister:
		return map[string]any{"provider": "apple.foundation-models", "model": "apple.fm.system.general", "generation": "fm-26.4",
			"on_device": true, "conditions": map[string]any{"ready": true, "on_power": true, "idle_seconds": 0}, "_meta": meta()}, true
	case gen.MethodAiWorkerConditions:
		return map[string]any{"worker_id": "demo-worker", "conditions": map[string]any{"ready": false, "on_power": false, "idle_seconds": 0}, "_meta": meta()}, true
	case gen.MethodAiJobClaim, gen.MethodAiJobProgress:
		return map[string]any{"worker_id": "demo-worker", "job_id": "j_none", "_meta": meta()}, true
	case gen.MethodAiJobComplete:
		return map[string]any{"worker_id": "demo-worker", "job_id": "j_none", "status": "skipped", "_meta": meta()}, true
	case gen.MethodAiActivity:
		return map[string]any{"repo_id": c.repo.ID}, true
	case gen.MethodAiResultsGet:
		return map[string]any{"repo_id": c.repo.ID, "subject": map[string]any{"kind": "doc", "id": c.doc.ID}}, true
	case gen.MethodAiRequest:
		return map[string]any{"repo_id": c.repo.ID, "task": "doc.summarize", "subject": map[string]any{"kind": "doc", "id": c.doc.ID}}, true
	}
	return nil, false
}

// topicParams returns the subscribe params of topic, or false when the coverage test has none for it.
func (c *coverageWorld) topicParams(topic gen.Topic) (gen.TopicParams, bool) {
	switch topic {
	case gen.TopicRepos:
		return &gen.ReposTopicParams{}, true
	case gen.TopicReposSummary:
		return &gen.ReposSummaryTopicParams{Scope: c.gscope()}, true
	case gen.TopicIndexProgress:
		return &gen.IndexProgressTopicParams{}, true
	case gen.TopicSettingsChanged:
		return &gen.SettingsTopicParams{}, true
	case gen.TopicToday:
		return &gen.TodayTopicParams{}, true
	case gen.TopicAgentsActivity:
		return &gen.AgentsActivityTopicParams{}, true
	case gen.TopicFindingsSettled:
		return &gen.FindingsSettledTopicParams{}, true
	case gen.TopicNotifications:
		return &gen.NotificationsTopicParams{}, true
	case gen.TopicDocumentsDetail:
		return &gen.DocumentDetailTopicParams{Scope: c.gscope(), DocUID: c.doc.ID}, true
	case gen.TopicDocumentsList:
		return &gen.DocumentsListTopicParams{Scope: c.gscope()}, true
	case gen.TopicRepoChanges:
		return &gen.TimelineTopicParams{Scope: c.gscope()}, true
	case gen.TopicAiJobs:
		return &gen.AIJobsTopicParams{WorkerID: "demo-worker"}, true
	case gen.TopicSystemTicks, gen.TopicAccountChanges:
		return nil, false
	}
	return nil, false
}

func (c *coverageWorld) gscope() gen.Scope {
	return gen.Scope{RepoID: c.repo.ID, Kind: gen.ScopeKindDefault}
}

// invoke calls method through the host's wrapped handler with params, and returns its result after Validate.
func invoke(ctx context.Context, ops map[string]gen.Handler[*gen.Principal], method string, params map[string]any) (any, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	h, ok := ops[method]
	if !ok {
		return nil, fmt.Errorf("%s has no handler", method)
	}
	res, err := h(ctx, &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser}, func(into any) error {
		return json.Unmarshal(raw, into)
	})
	if err != nil {
		return nil, err
	}
	v, ok := res.(validator)
	if !ok {
		return nil, fmt.Errorf("%s result %T has no Validate", method, res)
	}
	if err := v.Validate(); err != nil {
		return nil, fmt.Errorf("%s result invalid: %w", method, err)
	}
	return res, nil
}

// reshape copies v into out through JSON, so the test reads the typed fields of an untyped result.
func reshape(v, out any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// prepare runs the calls the others depend on: a judgment to undo, the first needs-you item and the verify
// proposal. A failure here is a failure of the coverage run itself.
func (c *coverageWorld) prepare(ctx context.Context, ops map[string]gen.Handler[*gen.Principal]) error {
	res, err := invoke(ctx, ops, gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{c.finding.ID}, "state": "dismissed", "extent": "item",
		"_meta": map[string]any{"idempotency_key": "coverage-prepare"},
	})
	if err != nil {
		return fmt.Errorf("prepare judgment: %w", err)
	}
	var jr gen.JudgmentResult
	if err := reshape(res, &jr); err != nil {
		return err
	}
	c.judgment = jr.JudgmentID

	res, err = invoke(ctx, ops, gen.MethodTodayList, map[string]any{"repo_id": c.repo.ID, "section": "needs_you", "limit": 50})
	if err != nil {
		return fmt.Errorf("prepare today.list: %w", err)
	}
	var list gen.TodayListResult
	if err := reshape(res, &list); err != nil {
		return err
	}
	if len(list.Items) == 0 {
		return errors.New("the first repo has no needs-you Today item")
	}
	c.item = list.Items[0].ItemID

	res, err = invoke(ctx, ops, gen.MethodDocumentsVerification, map[string]any{"scope": c.scope, "doc_uid": c.doc.ID})
	if err != nil {
		return fmt.Errorf("prepare documents.verification: %w", err)
	}
	var vf struct {
		Proposal struct {
			HeadCommit   string `json:"head_commit"`
			Dependencies []struct {
				DependencyID   string `json:"dependency_id"`
				DefaultChecked bool   `json:"default_checked"`
			} `json:"dependencies"`
		} `json:"proposal"`
	}
	if err := reshape(res, &vf); err != nil {
		return err
	}
	c.commit = vf.Proposal.HeadCommit
	for _, d := range vf.Proposal.Dependencies {
		if d.DefaultChecked {
			c.deps = append(c.deps, d.DependencyID)
		}
	}

	c.previewSHA = func() string {
		res, err := invoke(ctx, ops, gen.MethodAnnotationsExportPreview, map[string]any{"repo_id": c.repo.ID})
		var pv gen.AnnotationsExportPreview
		if err != nil || reshape(res, &pv) != nil {
			return ""
		}
		return pv.ProposedSha256
	}
	res, err = invoke(ctx, ops, gen.MethodAnnotationsList, map[string]any{"repo_id": c.repo.ID})
	if err != nil {
		return fmt.Errorf("prepare annotations.list: %w", err)
	}
	var al gen.AnnotationsListResult
	if err := reshape(res, &al); err != nil {
		return err
	}
	if len(al.Rules) == 0 {
		return errors.New("the first repo has no scope rule to revoke")
	}
	c.rule = al.Rules[0].ID

	res, err = invoke(ctx, ops, gen.MethodSessionsTranscripts, map[string]any{"repo_id": c.repo.ID})
	if err != nil {
		return fmt.Errorf("prepare sessions.transcripts: %w", err)
	}
	var tl gen.SessionsTranscriptsResult
	if err := reshape(res, &tl); err != nil {
		return err
	}
	if len(tl.Transcripts) == 0 {
		return errors.New("the first repo has no imported transcript")
	}
	c.transcript, c.lastTurn = tl.Transcripts[0].TranscriptID, tl.Transcripts[0].Turns
	return nil
}

// TestDemoServesEveryCatalogueOp checks, on the committed fixtures-demo, that every client request and every
// topic of the shell, reader and demo areas has a demo handler, that each answers with a valid result, and that
// each topic subscribes with a snapshot that validates.
func TestDemoServesEveryCatalogueOp(t *testing.T) {
	w := hosttest.World(t)
	h := hosttest.Host(t, &host.Config{World: w}, Areas()...)
	ops := h.Ops()
	topics := h.Topics()
	ctx := context.Background()

	cw := &coverageWorld{w: w}
	if len(w.Repos) == 0 {
		t.Fatal("fixtures-demo has no repositories")
	}
	cw.repo = w.Repos[0]
	cw.scope = map[string]any{"repo_id": cw.repo.ID, "kind": "default"}
	// The first document of the repo whose text the demo keeps and that carries a claim (the reader and the
	// claim evidence card need the text), and the first finding of the repo.
	for _, c := range w.Claims {
		d, ok := w.Doc(c.DocID)
		if !ok || d.RepoID != cw.repo.ID || d.Source == "" {
			continue
		}
		cw.doc, cw.claim = *d, c
		break
	}
	for _, f := range w.Findings {
		if f.RepoID == cw.repo.ID {
			cw.finding = f
			break
		}
	}
	if cw.doc.ID == "" || cw.claim.ID == "" || cw.finding.ID == "" {
		t.Fatalf("the first repo %s has no readable document with a claim, or no finding", cw.repo.ID)
	}
	if err := cw.prepare(ctx, ops); err != nil {
		t.Fatal(err)
	}

	var deferred []gen.OpSpec
	for _, op := range gen.Ops() {
		if !slices.Contains(coverageAreas, op.Area) || op.Notification {
			continue
		}
		// Removing the repository would leave the ops after it nothing to act on: it runs at the end, before reset.
		if op.Method == gen.MethodDemoReset || op.Method == gen.MethodReposRemove {
			deferred = append(deferred, op)
			continue
		}
		t.Run(op.Method, func(t *testing.T) {
			params, ok := cw.params(op.Method)
			if !ok {
				t.Fatalf("%s (area %s) has no coverage params", op.Method, op.Area)
			}
			_, err := invoke(ctx, ops, op.Method, params)
			if op.Method == gen.MethodReposAdd {
				// The demo has a fixed set of repositories: it answers with a plain refusal, not a crash.
				if err == nil || !strings.Contains(err.Error(), "can't add another") {
					t.Fatalf("repos.add in the demo: %v, want the plain refusal", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, op := range deferred {
		t.Run(op.Method, func(t *testing.T) {
			params, _ := cw.params(op.Method)
			if _, err := invoke(ctx, ops, op.Method, params); err != nil {
				t.Fatal(err)
			}
		})
	}

	for _, spec := range gen.Topics() {
		if !slices.Contains(coverageAreas, spec.Area) {
			continue
		}
		t.Run("topic "+string(spec.Name), func(t *testing.T) {
			src, ok := topics[spec.Name]
			if !ok || src == nil {
				t.Fatalf("topic %s (area %s) has no demo topic source", spec.Name, spec.Area)
			}
			params, ok := cw.topicParams(spec.Name)
			if !ok {
				t.Fatalf("topic %s has no coverage params", spec.Name)
			}
			stream, err := src.Subscribe(ctx, &session.TopicRequest{
				Principal: &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser},
				Topic:     spec.Name,
				Params:    params,
			})
			if err != nil {
				t.Fatalf("subscribe: %v", err)
			}
			v, ok := stream.Snapshot.(validator)
			if !ok {
				t.Fatalf("snapshot %T has no Validate", stream.Snapshot)
			}
			if err := v.Validate(); err != nil {
				t.Fatalf("snapshot invalid: %v", err)
			}
		})
	}
}
