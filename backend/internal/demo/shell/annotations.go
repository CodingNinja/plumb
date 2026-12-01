package shell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"path"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's Settings › Annotations (APP_DESIGN 9.5): where judgments live, the shared .plumb/annotations.json with
// its preview and export, the scope rules and refutations the person can revoke, and the ledger's JSON Lines export
// and import. Everything stays in memory: the demo never writes a file (demo.reset forgets it all).

// annotationsFile is the repository-relative path of the shared annotations file.
const annotationsFile = ".plumb/annotations.json"

// demoLedgerPath is the ledger the demo reports (it has no data directory of its own).
const demoLedgerPath = demoIndexLocation + "/ledger.sqlite"

// annotationsState is the demo's annotations world, per repository, made on first use.
type annotationsState struct {
	repos map[string]*repoAnnotations
	// exported are the ledger files "written" by ledger.export (path -> rows), so an import of one is unchanged.
	exported map[string]int
}

type repoAnnotations struct {
	rules       []gen.ScopeRuleRow
	refutations []gen.RefutationRow
	file        string // the shared file as it is in the repository; "" when it does not exist
	shared      bool   // consent share_annotations
}

func (a *Area) annotations() *annotationsState {
	if a.st.annotations == nil {
		a.st.annotations = &annotationsState{repos: map[string]*repoAnnotations{}, exported: map[string]int{}}
	}
	return a.st.annotations
}

// repoAnnotations returns the repository's annotations, seeding them on first use: three scope rules and one
// refutation, and, for the first repository, a shared file exported before its verifications were made (so its
// preview adds them).
func (a *Area) repoAnnotations(r *world.Repo) *repoAnnotations {
	st := a.annotations()
	if ra := st.repos[r.ID]; ra != nil {
		return ra
	}
	at := a.w.Manifest.AsOf.UTC()
	short := strings.TrimPrefix(r.ID, "r_")
	ra := &repoAnnotations{
		rules: []gen.ScopeRuleRow{
			{ID: "sr_" + short + "_3", Rule: "staleness.long_unchanged@1", PathGlob: "docs/adr/**",
				Reason: "Decision records are written once and kept as history", CreatedAt: at.Add(-50 * time.Hour)},
			{ID: "sr_" + short + "_2", Rule: "orphan.no_inbound@1", PathGlob: "docs/notes/**",
				Reason: "Scratch notes; nothing needs to link to them", CreatedAt: at.Add(-9 * 24 * time.Hour)},
			{ID: "sr_" + short + "_1", Rule: "integrity.broken_link@1", PathGlob: "CHANGELOG.md",
				Reason: "Old release notes link to pages that are gone", CreatedAt: at.Add(-23 * 24 * time.Hour)},
		},
		refutations: []gen.RefutationRow{
			{ID: "rf_" + short + "_1", Subject: "the sync service", Predicate: "uses", Object: "Redis",
				Reason:           "Redis was removed in the queue rewrite; the old design doc still says it",
				CorrectStatement: "The sync service uses the Postgres job queue", At: at.Add(-6 * 24 * time.Hour)},
		},
	}
	st.repos[r.ID] = ra
	if len(a.w.Repos) > 0 && a.w.Repos[0].ID == r.ID {
		ra.file = a.annotationsText(r, ra, false)
		ra.shared = true
	}
	return ra
}

// The entries of the shared file, one JSON object per line, in the field order of APP_DESIGN 9.5.
type (
	fileFindingState struct {
		Fingerprint string `json:"fingerprint"`
		Rule        string `json:"rule"`
		Doc         string `json:"doc"`
		State       string `json:"state"`
		Reason      string `json:"reason,omitzero"`
	}
	fileSuppression struct {
		Rule     string `json:"rule"`
		PathGlob string `json:"path_glob"`
		Reason   string `json:"reason,omitzero"`
	}
	fileDocOverride struct {
		Doc          string `json:"doc"`
		DocUID       string `json:"doc_uid"`
		AuthorityPin string `json:"authority_pin,omitzero"`
		Lifecycle    string `json:"lifecycle,omitzero"`
		SupersededBy string `json:"superseded_by,omitzero"`
	}
	fileVerification struct {
		Doc    string `json:"doc"`
		DocUID string `json:"doc_uid"`
		Commit string `json:"commit"`
		At     string `json:"at"`
		By     string `json:"by"`
	}
	fileRefutation struct {
		Subject          string `json:"subject"`
		Predicate        string `json:"predicate"`
		Object           string `json:"object"`
		Reason           string `json:"reason"`
		CorrectStatement string `json:"correct_statement,omitzero"`
		At               string `json:"at"`
	}
)

// annotationEntries are the repository's judgments by kind, in the file's key order.
type annotationEntries struct {
	findingStates, suppressions, docOverrides, verifications, tripwires, refutations []any
}

func (e *annotationEntries) count() int {
	return len(e.findingStates) + len(e.suppressions) + len(e.docOverrides) + len(e.verifications) + len(e.tripwires) + len(e.refutations)
}

// entries collects the repository's judgments: findings a person judged (the world's and the demo's), the scope
// rules, document annotations, verified documents and refutations. withVerifications false leaves the
// verifications out (the seeded file predates them).
func (a *Area) entries(r *world.Repo, ra *repoAnnotations, withVerifications bool) annotationEntries {
	var e annotationEntries
	for _, id := range a.sorted[r.ID] {
		f := &a.w.Findings[a.findings[id]]
		state, reason := f.State, f.StateReason
		if s := a.st.fs[id]; s != nil {
			state, reason = s.State, s.Reason
		} else if f.StateBy == "" {
			continue
		}
		e.findingStates = append(e.findingStates, fileFindingState{Fingerprint: f.Fingerprint, Rule: f.Rule, Doc: f.SubjectPath, State: state, Reason: reason})
	}
	for _, rule := range ra.rules {
		e.suppressions = append(e.suppressions, fileSuppression{Rule: rule.Rule, PathGlob: rule.PathGlob, Reason: rule.Reason})
	}
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != r.ID || d.Deleted {
			continue
		}
		if an := a.st.annot[d.ID]; an != nil && (an.Authority != "" || an.Lifecycle != "" || an.SupersededBy != "") {
			e.docOverrides = append(e.docOverrides, fileDocOverride{Doc: d.Path, DocUID: d.ID, AuthorityPin: an.Authority, Lifecycle: an.Lifecycle, SupersededBy: an.SupersededBy})
		}
		if withVerifications && d.Validity.State == world.ValidityVerified && d.Validity.VerifiedCommit != "" {
			by := d.Validity.VerifiedBy
			if by == "" {
				by = "human"
			}
			e.verifications = append(e.verifications, fileVerification{Doc: d.Path, DocUID: d.ID, Commit: d.Validity.VerifiedCommit,
				At: d.Validity.VerifiedAt.UTC().Format(time.RFC3339), By: by})
		}
	}
	for _, rf := range ra.refutations {
		e.refutations = append(e.refutations, fileRefutation{Subject: rf.Subject, Predicate: rf.Predicate, Object: rf.Object,
			Reason: rf.Reason, CorrectStatement: rf.CorrectStatement, At: rf.At.UTC().Format("2006-01-02")})
	}
	return e
}

// annotationsText is the shared file for the repository's judgments: stable key order and one entry per line, so
// a change to one judgment is a one-line change in the preview.
func (a *Area) annotationsText(r *world.Repo, ra *repoAnnotations, withVerifications bool) string {
	e := a.entries(r, ra, withVerifications)
	var b strings.Builder
	b.WriteString("{\n  \"version\": 1,\n  \"generated_by\": \"Plumb demo\",\n")
	sections := []struct {
		key  string
		rows []any
	}{
		{"finding_states", e.findingStates}, {"suppressions", e.suppressions}, {"doc_overrides", e.docOverrides},
		{"verifications", e.verifications}, {"tripwires", e.tripwires}, {"refutations", e.refutations},
	}
	for i, s := range sections {
		b.WriteString("  \"" + s.key + "\": [\n")
		for j, row := range s.rows {
			line, _ := json.Marshal(row)
			b.WriteString("    " + string(line))
			if j < len(s.rows)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString("  ]")
		if i < len(sections)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// fileEntries counts the entries of a shared file the demo wrote (one per line that opens an object).
func fileEntries(text string) int {
	n := 0
	for line := range strings.Lines(text) {
		if strings.HasPrefix(strings.TrimSpace(line), "{\"") {
			n++
		}
	}
	return n
}

func sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// diffLines is the line diff from old to next (longest common subsequence), in file order.
func diffLines(old, next string) []gen.ExportLine {
	split := func(s string) []string {
		var out []string
		for l := range strings.Lines(s) {
			out = append(out, strings.TrimSuffix(l, "\n"))
		}
		return out
	}
	x, y := split(old), split(next)
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := make([]gen.ExportLine, 0, max(len(x), len(y)))
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpSame, Text: x[i]})
			i, j = i+1, j+1
		case j < len(y) && (i == len(x) || lcs[i][j+1] >= lcs[i+1][j]):
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpAdd, Text: y[j]})
			j++
		default:
			out = append(out, gen.ExportLine{Op: gen.ExportLineOpRemove, Text: x[i]})
			i++
		}
	}
	return out
}

// AnnotationsStatus implements gen.ShellHandlers.
func (h *handlers) AnnotationsStatus(_ context.Context, _ *gen.Principal, p *gen.AnnotationsStatusParams) (*gen.AnnotationsStatusResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	ra := a.repoAnnotations(r)
	e := a.entries(r, ra, true)
	counts := gen.AnnotationCounts{
		FindingStates: int64(len(e.findingStates)), Suppressions: int64(len(e.suppressions)), DocOverrides: int64(len(e.docOverrides)),
		Verifications: int64(len(e.verifications)), Tripwires: int64(len(e.tripwires)), Refutations: int64(len(e.refutations)),
	}
	exists := ra.file != ""
	return &gen.AnnotationsStatusResult{
		LedgerPath: demoLedgerPath, LedgerBytes: 196608 + 512*int64(e.count()), Counts: counts,
		RepoFile: gen.AnnotationsRepoFile{Path: annotationsFile, Exists: exists, Entries: int64(fileEntries(ra.file)), InUse: exists},
		Shared:   ra.shared,
		Waiting: []gen.WaitingJudgment{{
			DocPath: path.Join("docs", "guides", "old-onboarding.md"), Kinds: []string{"finding_states", "verifications"},
			Count: 2, Since: a.w.Manifest.AsOf.UTC().Add(-3 * 24 * time.Hour),
		}},
		Meta: a.meta(r.ID),
	}, nil
}

// AnnotationsExportPreview implements gen.ShellHandlers.
func (h *handlers) AnnotationsExportPreview(_ context.Context, _ *gen.Principal, p *gen.AnnotationsExportPreviewParams) (*gen.AnnotationsExportPreview, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	ra := a.repoAnnotations(r)
	next := a.annotationsText(r, ra, true)
	return &gen.AnnotationsExportPreview{
		Path: annotationsFile, CurrentText: ra.file, ProposedText: next, ProposedSha256: sha(next),
		Unchanged: next == ra.file, Lines: diffLines(ra.file, next), Meta: a.meta(r.ID),
	}, nil
}

// AnnotationsExport implements gen.ShellHandlers: the demo keeps the "written" file in memory.
func (h *handlers) AnnotationsExport(_ context.Context, _ *gen.Principal, p *gen.AnnotationsExportParams) (*gen.AnnotationsExportResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	ra := a.repoAnnotations(r)
	next := a.annotationsText(r, ra, true)
	if sha(next) != p.ProposedSha256 {
		return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.annotations.preview_changed",
			"Your judgments changed since the preview. Look at the new preview, then export again.", false, map[string]string{"repo_id": r.ID})
	}
	ra.file, ra.shared = next, true
	return &gen.AnnotationsExportResult{Path: annotationsFile, Bytes: int64(len(next))}, nil
}

// AnnotationsList implements gen.ShellHandlers.
func (h *handlers) AnnotationsList(_ context.Context, _ *gen.Principal, p *gen.AnnotationsListParams) (*gen.AnnotationsListResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	ra := a.repoAnnotations(r)
	return &gen.AnnotationsListResult{Rules: slices.Clone(ra.rules), Refutations: slices.Clone(ra.refutations), Meta: a.meta(r.ID)}, nil
}

// AnnotationsRevoke implements gen.ShellHandlers.
func (h *handlers) AnnotationsRevoke(_ context.Context, _ *gen.Principal, p *gen.AnnotationsRevokeParams) (*gen.AnnotationsRevokeResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.readable(p.RepoID)
	if err != nil {
		return nil, err
	}
	ra := a.repoAnnotations(r)
	n := len(ra.rules) + len(ra.refutations)
	switch p.Kind {
	case gen.AnnotationRevokeKindRule:
		ra.rules = slices.DeleteFunc(ra.rules, func(x gen.ScopeRuleRow) bool { return x.ID == p.ID })
	case gen.AnnotationRevokeKindRefutation:
		ra.refutations = slices.DeleteFunc(ra.refutations, func(x gen.RefutationRow) bool { return x.ID == p.ID })
	default:
		return nil, invalidParams("kind must be rule or refutation")
	}
	if len(ra.rules)+len(ra.refutations) == n {
		return nil, notFound(string(p.Kind), p.ID)
	}
	return &gen.AnnotationsRevokeResult{}, nil
}

// ledgerRows is how many judgment rows the demo's ledger holds, all repositories together.
func (a *Area) ledgerRows() (rows, repos int) {
	for i := range a.w.Repos {
		r := &a.w.Repos[i]
		if r.Access == world.AccessLost || a.settingsState().removed[r.ID] {
			continue
		}
		e := a.entries(r, a.repoAnnotations(r), true)
		rows += e.count()
		repos++
	}
	return rows, repos
}

func absolutePath(p string) error {
	if !path.IsAbs(p) || path.Clean(p) != p {
		return invalidParams("path must be an absolute path to a file")
	}
	return nil
}

// LedgerExport implements gen.ShellHandlers: the demo remembers the export instead of writing the file.
func (h *handlers) LedgerExport(_ context.Context, _ *gen.Principal, p *gen.LedgerExportParams) (*gen.LedgerExportResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := absolutePath(p.Path); err != nil {
		return nil, err
	}
	st := a.annotations()
	if _, done := st.exported[p.Path]; done && !p.Overwrite {
		return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.ledger.file_exists",
			"A file with that name already exists. Choose another name, or replace it.", false, map[string]string{"path": p.Path})
	}
	rows, repos := a.ledgerRows()
	st.exported[p.Path] = rows
	return &gen.LedgerExportResult{Path: p.Path, Bytes: 96 + 340*int64(rows), Rows: int64(rows), Repos: int64(repos)}, nil
}

// LedgerImport implements gen.ShellHandlers. Importing a file this demo exported changes nothing; any other file
// is answered as a ledger from another Mac: a few new judgments, one conflict where this Mac's judgment is newer,
// one that waits for its document, and one repository that is not added here.
func (h *handlers) LedgerImport(_ context.Context, _ *gen.Principal, p *gen.LedgerImportParams) (*gen.LedgerImportResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := absolutePath(p.Path); err != nil {
		return nil, err
	}
	if rows, ours := a.annotations().exported[p.Path]; ours {
		return &gen.LedgerImportResult{Unchanged: int64(rows), Conflicts: []gen.LedgerConflict{}, UnmatchedRepos: []string{}}, nil
	}
	rows, _ := a.ledgerRows()
	conflict := gen.LedgerConflict{Kind: "suppressions", Kept: gen.LedgerConflictKeptExisting,
		Reason: "This Mac's judgment is newer, so it was kept."}
	if len(a.w.Repos) > 0 {
		if ra := a.repoAnnotations(&a.w.Repos[0]); len(ra.rules) > 0 {
			conflict.Reason = "This Mac's rule for " + ra.rules[0].PathGlob + " is newer, so it was kept."
		}
	}
	return &gen.LedgerImportResult{
		Imported: 3, Unchanged: int64(max(rows-1, 0)), Conflicts: []gen.LedgerConflict{conflict}, Waiting: 1,
		UnmatchedRepos: []string{"/Users/you/code/old-prototype"},
	}, nil
}
