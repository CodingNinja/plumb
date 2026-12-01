package shell

import (
	"context"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core/repo"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	svcrepos "plumb.app/backend/internal/service/repos"
	"plumb.app/backend/internal/service/rules"
	svc "plumb.app/backend/internal/service/settings"
)

// demoIndexLocation is the index location the demo reports (it has no data directory of its own).
const demoIndexLocation = "~/Library/Application Support/Plumb"

// demoPolicy is the demo world's organisation policy: it locks one repository key, so the app's locked rows can be
// seen and tested without an organisation.
var demoPolicy = map[string]any{cs.FilesMaxSource: int64(2)}

// settingsState is the demo's stored user layers (in memory; demo.reset clears them).
type settingsState struct {
	service map[string]any
	repos   map[string]map[string]any
	removed map[string]bool
	names   map[string]string // repos.update: the name the person gave a repository
	// activityGone is set once privacy.deleteActivity has run: the demo's activity record is then empty (fp_privacy.go).
	activityGone bool
}

func (a *Area) settingsState() *settingsState {
	if a.st.settings == nil {
		a.st.settings = &settingsState{service: map[string]any{}, repos: map[string]map[string]any{}, removed: map[string]bool{}, names: map[string]string{}}
	}
	return a.st.settings
}

func (a *Area) settingsView(scope cs.Scope, repoID string) cs.View {
	st := a.settingsState()
	if scope == cs.ScopeService {
		return cs.View{
			Scope: scope, Revision: cs.Revision(st.service), IndexLocation: demoIndexLocation,
			Values: cs.Resolve(scope, cs.Layer{Source: cs.SourceUser, Values: st.service}),
		}
	}
	user := st.repos[repoID]
	return cs.View{
		Scope: scope, RepoID: repoID, Revision: cs.Revision(user),
		Values: cs.Resolve(scope, cs.Layer{Source: cs.SourceUser, Values: user}, cs.Layer{Source: cs.SourcePolicy, Values: demoPolicy}),
	}
}

func (a *Area) settingsTarget(scope gen.SettingScope, repoID string) (cs.Scope, error) {
	if scope == gen.SettingScopeRepo {
		if _, err := a.readable(repoID); err != nil {
			return "", err
		}
		return cs.ScopeRepo, nil
	}
	if repoID != "" {
		return "", gen.ErrInvalidParams
	}
	return cs.ScopeService, nil
}

// SettingsSchema implements gen.ShellHandlers.
func (h *handlers) SettingsSchema(context.Context, *gen.Principal, *gen.SettingsSchemaParams) (*gen.SettingsSchemaResult, error) {
	return svc.SchemaResult(h.a.h.Clock().Now()), nil
}

// RulesCatalog implements gen.ShellHandlers: the demo shows the real catalogue (it describes the software).
func (h *handlers) RulesCatalog(context.Context, *gen.Principal, *gen.RulesCatalogParams) (*gen.RulesCatalogResult, error) {
	return rules.Catalog(h.a.h.Clock().Now()), nil
}

// SettingsGet implements gen.ShellHandlers.
func (h *handlers) SettingsGet(_ context.Context, _ *gen.Principal, p *gen.SettingsGetParams) (*gen.SettingsState, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	scope, err := a.settingsTarget(p.Scope, p.RepoID)
	if err != nil {
		return nil, err
	}
	v := a.settingsView(scope, p.RepoID)
	return svc.View(&v, a.h.Clock().Now()), nil
}

// SettingsUpdate implements gen.ShellHandlers. A change that needs a re-index starts a demo index run.
func (h *handlers) SettingsUpdate(_ context.Context, _ *gen.Principal, p *gen.SettingsUpdateParams) (*gen.SettingsUpdateResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	scope, err := a.settingsTarget(p.Scope, p.RepoID)
	if err != nil {
		return nil, err
	}
	st := a.settingsState()
	before := a.settingsView(scope, p.RepoID)
	user := st.service
	if scope == cs.ScopeRepo {
		user = st.repos[p.RepoID]
	}
	next, err := cs.Plan(scope, user, before.Values, svc.Changes(p.Changes), p.IfRevision)
	if err != nil {
		return nil, svc.MapError(err)
	}
	if scope == cs.ScopeService {
		st.service = next
	} else {
		st.repos[p.RepoID] = next
	}
	after := a.settingsView(scope, p.RepoID)
	if scope == cs.ScopeService {
		a.syncCheckHides()
	}
	_, reindex := cs.Diff(before.Values, after.Values)
	res := &gen.SettingsUpdateResult{Settings: *svc.View(&after, a.h.Clock().Now()), Reindex: reindex}
	if res.Reindex == nil {
		res.Reindex = []string{}
	}
	if len(reindex) > 0 {
		if r, err := a.readable(p.RepoID); err == nil {
			res.JobID = a.nextJob(r.ID)
			a.startRun(r, res.JobID, 0)
		}
	}
	a.emit(gen.TopicSettingsChanged, svc.TopicKey, gen.EventKindSettingsUpdatedV1, &res.Settings)
	return res, nil
}

func (a *Area) nextJob(repoID string) string {
	a.st.jobs++
	return "job_" + strings.TrimPrefix(repoID, "r_") + "_" + strconv.Itoa(a.st.jobs)
}

// ScopesIndex implements gen.ShellHandlers: the demo indexes every scope already, so it only runs a short index.
func (h *handlers) ScopesIndex(_ context.Context, _ *gen.Principal, p *gen.ScopesIndexParams) (*gen.ScopeIndexResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := svc.SnapshotKey(&p.Scope); err != nil {
		return nil, err
	}
	r, err := a.readable(p.Scope.RepoID)
	if err != nil {
		return nil, err
	}
	job := a.nextJob(r.ID)
	a.startRun(r, job, 0)
	return &gen.ScopeIndexResult{JobID: job}, nil
}

// ReposRemove implements gen.ShellHandlers: the repository leaves the demo's lists until demo.reset.
func (h *handlers) ReposRemove(_ context.Context, _ *gen.Principal, p *gen.ReposRemoveParams) (*gen.RepoRemoveResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.repo(p.RepoID)
	if err != nil {
		return nil, err
	}
	a.settingsState().removed[r.ID] = true
	a.emit(gen.TopicRepos, "", gen.EventKindRepoRemovedV1, &gen.RepoRemoved{RepoID: r.ID})
	return &gen.RepoRemoveResult{RepoID: r.ID, DeletedBytes: int64(r.DocCount) * 48 << 10}, nil
}

// ReposUpdate implements gen.ShellHandlers: the demo keeps the new name in memory (demo.reset forgets it) and
// publishes the row, as plumbd does.
func (h *handlers) ReposUpdate(_ context.Context, _ *gen.Principal, p *gen.ReposUpdateParams) (*gen.RepoRow, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.repo(p.RepoID)
	if err != nil || a.settingsState().removed[p.RepoID] {
		return nil, notFound("repo", p.RepoID)
	}
	if p.Name != "" {
		name, err := repo.CleanDisplayName(p.Name)
		if err != nil {
			return nil, svcrepos.NameError(err)
		}
		a.settingsState().names[r.ID] = name
	}
	row := a.repoRow(r)
	a.emit(gen.TopicRepos, "", gen.EventKindRepoUpdatedV1, &row)
	return &row, nil
}

// hideChecksOff is the hide reason of a Today item whose finding's check is turned off. It is internal: no client
// sees it (the item is simply not listed), so it is not a gen.TodayRemovalReason.
const hideChecksOff = "checks_off"

// syncCheckHides hides the Today items of findings whose check is turned off, and brings them back when it is
// turned on again (only the ones it hid: a snoozed or judged item stays as it is).
func (a *Area) syncCheckHides() {
	for i := range a.st.items {
		it := &a.st.items[i]
		idx, ok := a.findings[it.FindingID]
		if it.FindingID == "" || !ok {
			continue
		}
		switch off := a.turnedOff(&a.w.Findings[idx]); {
		case off && it.hide == "":
			it.hide = hideChecksOff
		case !off && it.hide == hideChecksOff:
			it.hide = ""
		}
	}
}

func (a *Area) registerSettingsTopic(r *host.Registry) {
	r.Topic(gen.TopicSettingsChanged, a.h.Bus().Source(gen.TopicSettingsChanged, host.BusTopic{
		Key: func(*session.TopicRequest) (string, error) { return svc.TopicKey, nil },
		Snapshot: func(context.Context, *session.TopicRequest) (gen.TopicSnapshot, error) {
			a.mu.Lock()
			defer a.mu.Unlock()
			v := a.settingsView(cs.ScopeService, "")
			return &gen.SettingsSnapshot{Service: *svc.View(&v, a.h.Clock().Now())}, nil
		},
	}))
}

// ReposAdd implements gen.ShellHandlers: the demo has a fixed set of repositories, so adding one is refused plainly.
func (h *handlers) ReposAdd(_ context.Context, _ *gen.Principal, _ *gen.ReposAddParams) (*gen.RepoAddResult, error) {
	return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable",
		"The demo has a fixed set of repositories; it can't add another.", false, nil)
}
