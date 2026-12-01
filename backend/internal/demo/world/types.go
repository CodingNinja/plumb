package world

import "time"

// Manifest is fixtures-demo/manifest.json. AsOf is an explicit UTC instant: the demo's default frozen start
// instant. Nothing in the world depends on the wall clock (seam S14).
type Manifest struct {
	Kind          string        `json:"kind"`
	WorldVersion  int           `json:"world_version"`
	GeneratedFrom GeneratedFrom `json:"generated_from"`
	AsOf          time.Time     `json:"as_of"`
}

// GeneratedFrom names the fixture the world was derived from.
type GeneratedFrom struct {
	Profile          string `json:"profile"`
	Seed             int64  `json:"seed"`
	GeneratorVersion int    `json:"generator_version"`
	HeadCommit       string `json:"head_commit"`
}

// Repo access and index states.
const (
	AccessOK   = "ok"
	AccessLost = "lost"

	IndexReady    = "ready"
	IndexIndexing = "indexing"
	IndexStale    = "stale"
	IndexEmpty    = "empty"
)

// Repo is one repository row with its designed UI state.
type Repo struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Design        string      `json:"design"` // full, subset, lost_access, empty, shallow
	Access        string      `json:"access"`
	IndexState    string      `json:"index_state"`
	Indexing      *Progress   `json:"indexing,omitzero"`
	QuietStart    *QuietStart `json:"quiet_start,omitzero"`
	LastSnapshot  time.Time   `json:"last_snapshot_at,omitzero"`
	ResultsStale  bool        `json:"results_stale,omitzero"`
	DefaultBranch string      `json:"default_branch,omitzero"`
	HeadCommit    string      `json:"head_commit,omitzero"`
	Branches      []Branch    `json:"branches"`
	Worktrees     []Worktree  `json:"worktrees"`
	Tags          []string    `json:"tags"`
	Shallow       *Shallow    `json:"shallow,omitzero"`
	DocCount      int         `json:"doc_count"`
	CommitCount   int         `json:"commit_count"`
	Menu          MenuBarRepo `json:"menu_bar"`
	StateCopy     []string    `json:"state_copy,omitzero"`
	DemoLabel     string      `json:"demo_label,omitzero"`
}

// Progress is a determinate count ("Indexing 28/44"), never a spinner.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// QuietStart is the first-seven-days state of a repo (APP_DESIGN 4.5.3).
type QuietStart struct {
	Day         int  `json:"day"`
	Of          int  `json:"of"`
	Held        int  `json:"held"`
	Over        bool `json:"over"`
	Transition  bool `json:"transition_announced"`
	Dismissable bool `json:"dismissable"`
}

// Branch is a git branch.
type Branch struct {
	Name    string `json:"name"`
	Head    string `json:"head"`
	Default bool   `json:"default,omitzero"`
	Merged  bool   `json:"merged,omitzero"`
	Ahead   int    `json:"ahead,omitzero"`
	NewDocs int    `json:"new_docs,omitzero"`
}

// Worktree is a linked git worktree with its uncommitted documents.
type Worktree struct {
	Name      string   `json:"name"`
	Branch    string   `json:"branch"`
	Head      string   `json:"head"`
	DirtyDocs []string `json:"dirty_docs"`
}

// Shallow describes a shallow clone: "History starts 1 Sep (shallow clone)".
type Shallow struct {
	Depth         int       `json:"depth"`
	HistoryStarts time.Time `json:"history_starts"`
	Message       string    `json:"message"`
}

// Menu bar states (APP_DESIGN 4.10).
const (
	MenuNeedsYou = "needs_you"
	MenuDrifting = "drifting"
	MenuQuiet    = "all_quiet"
	MenuLost     = "lost_access"
	MenuEmpty    = "empty"
)

// MenuBarRepo is the row of one repo in the menu bar extra.
type MenuBarRepo struct {
	State    string `json:"state"`
	NeedsYou int    `json:"needs_you"`
	Line     string `json:"line"`
	Detail   string `json:"detail,omitzero"`
}

// Basis values (the certainty grammar).
const (
	BasisObserved   = "observed"
	BasisInferred   = "inferred"
	BasisHypothesis = "hypothesis"
)

// Basis is a value with the basis and reason a real engine would state for it.
type Basis struct {
	Value      string  `json:"value"`
	Basis      string  `json:"basis"`
	Confidence float64 `json:"confidence,omitzero"`
	Reason     string  `json:"reason"`
}

// Signal is one signed contribution with its detail: a freshness penalty or an authority bonus.
type Signal struct {
	ID     string  `json:"id"`
	Points float64 `json:"points"`
	Detail string  `json:"detail"`
}

// Authority labels.
const (
	AuthSourceOfTruth = "source_of_truth"
	AuthCurrent       = "current"
	AuthProposal      = "proposal"
	AuthWorkingNotes  = "working_notes"
	AuthHistorical    = "historical"
	AuthSuperseded    = "superseded"
)

// Authority is the authority label of a doc with its signals.
type Authority struct {
	Label      string   `json:"label"`
	Basis      string   `json:"basis"`
	Reason     string   `json:"reason"`
	Contested  bool     `json:"contested,omitzero"`
	Signals    []Signal `json:"signals"`
	SupersedBy string   `json:"superseded_by,omitzero"`
}

// Lifecycle values.
const (
	LifeActive     = "active"
	LifeCompleted  = "completed"
	LifeSuperseded = "superseded"
	LifeArchived   = "archived"
	LifeHistorical = "historical"
	LifeDraft      = "draft"
)

// Lifecycle is the lifecycle of a doc and, for plans, its task progress.
type Lifecycle struct {
	Final  string    `json:"final"`
	Basis  string    `json:"basis"`
	Reason string    `json:"reason"`
	Tasks  *Progress `json:"tasks,omitzero"`
}

// Actor says who did something.
type Actor struct {
	Kind  string `json:"kind"` // human, agent, system
	Name  string `json:"name"`
	Agent string `json:"agent,omitzero"`
}

// Change is a commit that touched a doc.
type Change struct {
	Commit  string    `json:"commit"`
	At      time.Time `json:"at"`
	Actor   Actor     `json:"actor"`
	Subject string    `json:"subject"`
}

// Freshness bands (APP_DESIGN 10.6).
const (
	BandFresh    = "fresh"
	BandDrifting = "drifting"
	BandStale    = "stale"
	BandUnknown  = "unknown"
	BandExempt   = "exempt"
)

// Freshness is the freshness of a doc. Score is 100 minus the sum of the Contributions' Points, rounded and
// clamped to 0..100; it is zero and unused for Unknown and Exempt docs. Rule is the rule that would compute it.
type Freshness struct {
	Band          string   `json:"band"`
	Score         int      `json:"score"`
	Rule          string   `json:"rule"`
	Basis         string   `json:"basis"`
	BaselineKind  string   `json:"baseline_kind"`
	BaselineAt    string   `json:"baseline_at,omitzero"`
	AgeDays       int      `json:"age_days"`
	Contributions []Signal `json:"contributions"`
	Reason        string   `json:"reason"`
}

// Validity states.
const (
	ValidityVerified       = "verified"
	ValidityUnverified     = "unverified"
	ValidityEvidenceBroken = "evidence_broken"
	ValidityChanged        = "evidence_changed"
)

// Validity is the seal of a doc, with the verification it comes from (ledger-seed).
type Validity struct {
	State          string    `json:"state"`
	Reason         string    `json:"reason"`
	VerifiedCommit string    `json:"verified_commit,omitzero"`
	VerifiedAt     time.Time `json:"verified_at,omitzero"`
	VerifiedBy     string    `json:"verified_by,omitzero"`
	Method         string    `json:"method,omitzero"`
	Note           string    `json:"note,omitzero"`
}

// Banner kinds (APP_DESIGN 4.5.9).
const (
	BannerSuperseded  = "superseded"
	BannerHistorical  = "historical"
	BannerWorkingNote = "working_notes"
	BannerProposal    = "proposal"
	BannerDeleted     = "deleted"
	BannerOtherBranch = "other_branch"
)

// Banner is a safety banner above a doc.
type Banner struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Target string `json:"target,omitzero"` // path of the current doc, for superseded
	Commit string `json:"commit,omitzero"`
	Branch string `json:"branch,omitzero"`
}

// Doc is one document. ID is a content hash of the repo id and the doc's first path (seam S8).
type Doc struct {
	ID             string            `json:"id"`
	RepoID         string            `json:"repo_id"`
	Path           string            `json:"path"`
	FirstPath      string            `json:"first_path"`
	Title          string            `json:"title"`
	Branch         string            `json:"branch"`
	Status         string            `json:"status"` // clean, modified, untracked
	Intent         Basis             `json:"intent"`
	Authority      Authority         `json:"authority"`
	Lifecycle      Lifecycle         `json:"lifecycle"`
	Words          int               `json:"words"`
	ReadingMinutes int               `json:"reading_minutes"`
	Bytes          int64             `json:"bytes"`
	Tags           []string          `json:"tags"`
	Frontmatter    map[string]string `json:"frontmatter"`
	CreatedBy      Change            `json:"created_by"`
	LastChange     Change            `json:"last_change"`
	Freshness      Freshness         `json:"freshness"`
	Validity       Validity          `json:"validity"`
	Banners        []Banner          `json:"banners"`
	Source         string            `json:"source,omitzero"` // path below world/docs/ when the raw markdown is committed
	ReaderSet      bool              `json:"reader_set,omitzero"`
	Unreadable     bool              `json:"unreadable,omitzero"`  // permission denied: a flag, not a real file mode
	SourceOnly     bool              `json:"source_only,omitzero"` // over 2 MB: source mode only; a flag, not a real file
	Empty          bool              `json:"empty,omitzero"`
	Deleted        bool              `json:"deleted,omitzero"`
	Demo           bool              `json:"demo_fixture,omitzero"`
	Symbols        []string          `json:"mentions,omitzero"`
}

// Link statuses (APP_DESIGN 10.5).
const (
	LinkOK             = "ok"
	LinkMissingFile    = "missing_file"
	LinkMissingAnchor  = "missing_anchor"
	LinkCaseMismatch   = "case_mismatch"
	LinkRenamed        = "renamed_to"
	LinkExternal       = "external_unchecked"
	LinkOutsideRepo    = "outside_repo"
	LinkMissingSymbol  = "missing_symbol"
	LinkMissingCommand = "missing_command"
	LinkNotCheckedOut  = "ok_not_checked_out"
	LinkKindLink       = "link"
	LinkKindMention    = "mention"
	LinkKindWikilink   = "wikilink"
	LinkKindImage      = "image"
	LinkKindAutolink   = "autolink"
)

// Link is an edge from a doc to a target.
type Link struct {
	ID        string `json:"id"`
	RepoID    string `json:"repo_id"`
	FromDoc   string `json:"from_doc"`
	FromPath  string `json:"from_path"`
	Line      int    `json:"line"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Target    string `json:"target"`
	Resolved  string `json:"resolved,omitzero"`
	Anchor    string `json:"anchor,omitzero"`
	ToDoc     string `json:"to_doc,omitzero"`
	Status    string `json:"status"`
	RenamedTo string `json:"renamed_to,omitzero"`
	Reason    string `json:"reason"`
}

// Commit is one commit of a repo's history.
type Commit struct {
	Hash    string    `json:"hash"`
	RepoID  string    `json:"repo_id"`
	At      time.Time `json:"at"`
	Actor   Actor     `json:"actor"`
	Subject string    `json:"subject"`
	Branch  string    `json:"branch"`
	Docs    int       `json:"docs"`
	Files   int       `json:"files"`
}

// DocChange is one row of a doc's history (git log of the doc).
type DocChange struct {
	RepoID string `json:"repo_id"`
	DocID  string `json:"doc_id"`
	Commit string `json:"commit"`
	Change string `json:"change"` // A, M, D, R
	From   string `json:"from,omitzero"`
}

// History is every commit and the per-doc history rows.
type History struct {
	Commits []Commit    `json:"commits"`
	Changes []DocChange `json:"changes"`
}

// Finding states (APP_DESIGN 4.11.1).
const (
	StateSuspected   = "suspected"
	StateConfirmed   = "confirmed"
	StateResolved    = "resolved"
	StateVerified    = "verified_correct"
	StateHistorical  = "historical"
	StateIntentional = "intentional_exception"
	StateDismissed   = "dismissed"
	StateSuppressed  = "suppressed"
)

// Actor kinds of a finding state.
const (
	ByNobody = ""
	BySystem = "system"
	ByMac    = "user_mac"
	ByPhone  = "user_phone"
	ByAgent  = "agent"
)

// Severities.
const (
	SevCritical = "critical"
	SevHigh     = "high"
	SevMedium   = "medium"
	SevLow      = "low"
	SevInfo     = "info"
)

// AIHypothesis is an AI line: always basis hypothesis, with model, prompt version, input hash and date.
type AIHypothesis struct {
	Text          string    `json:"text"`
	Basis         string    `json:"basis"`
	Model         string    `json:"model"`
	PromptVersion string    `json:"prompt_version"`
	InputHash     string    `json:"input_hash"`
	At            time.Time `json:"at"`
}

// Evidence is one evidence line of a finding, claim or item.
type Evidence struct {
	Text   string `json:"text"`
	Basis  string `json:"basis"`
	Weight int    `json:"weight"`
	Kind   string `json:"kind"` // file, doc, commit, ledger, rule
	Path   string `json:"path,omitzero"`
	Line   int    `json:"line,omitzero"`
	Commit string `json:"commit,omitzero"`
}

// Finding is one finding of a repo.
type Finding struct {
	ID            string        `json:"id"`
	RepoID        string        `json:"repo_id"`
	Fingerprint   string        `json:"fingerprint"`
	Rule          string        `json:"rule"`
	Category      string        `json:"category"`
	Severity      string        `json:"severity"`
	Basis         string        `json:"basis"`
	DefaultState  string        `json:"default_state"`
	State         string        `json:"state"`
	StateBy       string        `json:"state_by,omitzero"`
	StateAt       time.Time     `json:"state_at,omitzero"`
	StateReason   string        `json:"state_reason,omitzero"`
	ResolvedBy    string        `json:"resolved_by_commit,omitzero"`
	ScopeID       string        `json:"scope_id,omitzero"`
	Attested      bool          `json:"attested,omitzero"` // an agent said so; never effective
	Reopened      bool          `json:"reopened,omitzero"` // evidence changed after a judgment
	SubjectKind   string        `json:"subject_kind"`
	SubjectID     string        `json:"subject_id"`
	SubjectPath   string        `json:"subject_path"`
	SubjectLine   int           `json:"subject_line,omitzero"`
	Title         string        `json:"title"`
	Summary       string        `json:"summary"`
	Evidence      []Evidence    `json:"evidence"`
	Suggestion    string        `json:"suggestion,omitzero"`
	FixPrompt     string        `json:"fix_prompt,omitzero"`
	EvidenceHash  string        `json:"evidence_hash"`
	DetectedAt    time.Time     `json:"detected_at"`
	FirstSeen     string        `json:"first_seen_commit,omitzero"`
	Scenario      string        `json:"scenario"`
	AI            *AIHypothesis `json:"ai,omitzero"`
	AIPending     bool          `json:"ai_pending,omitzero"`
	RelatedDocIDs []string      `json:"related_docs,omitzero"`
}

// Claim statuses (the reader margin pins).
const (
	ClaimSupported  = "supported"
	ClaimChanged    = "evidence_changed"
	ClaimContradict = "contradicted"
	ClaimUnsupport  = "unsupported"
	ClaimAIUnchk    = "ai_extracted_unchecked"
	ClaimRefuted    = "refuted"
)

// Claim is a claim extracted from a doc, with its evidence.
type Claim struct {
	ID         string        `json:"id"`
	RepoID     string        `json:"repo_id"`
	DocID      string        `json:"doc_id"`
	Line       int           `json:"line"`
	Text       string        `json:"text"`
	Subject    string        `json:"subject"`
	Predicate  string        `json:"predicate"`
	Object     string        `json:"object"`
	Epistemic  string        `json:"epistemic"` // asserted, hedged, proxy
	Label      string        `json:"label,omitzero"`
	Status     string        `json:"status"`
	Basis      string        `json:"basis"`
	Reason     string        `json:"reason"`
	Scenario   string        `json:"scenario"`
	Evidence   []Evidence    `json:"evidence"`
	FindingIDs []string      `json:"finding_ids,omitzero"`
	AI         *AIHypothesis `json:"ai,omitzero"`
}

// SessionDoc is one doc line of a session receipt.
type SessionDoc struct {
	DocID      string `json:"doc_id"`
	Change     string `json:"change"` // NEW, CHG, DEL
	Intent     string `json:"intent"`
	Lifecycle  string `json:"lifecycle"`
	Progress   string `json:"progress,omitzero"`
	Artifact   bool   `json:"session_artifact,omitzero"`
	ChangeFact string `json:"change_fact,omitzero"`
}

// SessionRead is a doc the agent read while it had open findings.
type SessionRead struct {
	DocID    string    `json:"doc_id"`
	At       time.Time `json:"at"`
	Findings int       `json:"open_findings"`
	Note     string    `json:"note"`
}

// Session is an agent session (a Morning Review unit).
type Session struct {
	ID             string        `json:"id"`
	RepoID         string        `json:"repo_id"`
	Agent          string        `json:"agent"`
	Model          string        `json:"model,omitzero"`
	Branch         string        `json:"branch"`
	Start          time.Time     `json:"start"`
	End            time.Time     `json:"end,omitzero"`
	Live           bool          `json:"live,omitzero"`
	Exact          bool          `json:"exact"` // false: inferred from commit trailers ("inferred ◐")
	Source         string        `json:"source"`
	Rule           string        `json:"rule,omitzero"`
	Commits        []string      `json:"commits"`
	Docs           []SessionDoc  `json:"docs"`
	Reads          []SessionRead `json:"reads"`
	CouldntVerify  []string      `json:"couldnt_verify,omitzero"`
	Gate           string        `json:"gate,omitzero"`
	Reviewed       bool          `json:"reviewed,omitzero"`
	Turns          int           `json:"turns,omitzero"`
	TranscriptPath string        `json:"transcript,omitzero"`
}

// Scope is a suppression rule (⌥E whole doc, ⇧⌥E rule for docs like this).
type Scope struct {
	ID        string    `json:"id"`
	RepoID    string    `json:"repo_id"`
	Kind      string    `json:"kind"` // doc, rule_for_docs_like_this
	Rule      string    `json:"rule"`
	Glob      string    `json:"glob,omitzero"`
	DocID     string    `json:"doc_id,omitzero"`
	Reason    string    `json:"reason"`
	CreatedBy Actor     `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	Expires   time.Time `json:"expires_at,omitzero"`
	Revoked   bool      `json:"revoked,omitzero"`
}

// Judgment is one ledger row (a judgment, a verification, an override or a refutation), from ledger-seed.
type Judgment struct {
	ID       string    `json:"id"`
	RepoID   string    `json:"repo_id"`
	DocID    string    `json:"doc_id"`
	Kind     string    `json:"kind"` // finding_state, verification, doc_override, refutation
	State    string    `json:"state,omitzero"`
	At       time.Time `json:"at"`
	Actor    Actor     `json:"actor"`
	Basis    string    `json:"basis"`
	Note     string    `json:"note,omitzero"`
	Commit   string    `json:"commit,omitzero"`
	Scenario string    `json:"scenario"`
	Attested bool      `json:"attested,omitzero"`
}

// Item kinds (APP_DESIGN 4.5.3).
const (
	ItemSessionReceipt      = "session_receipt"
	ItemNewDocument         = "new_document"
	ItemSignificantChange   = "significant_change"
	ItemFinding             = "finding"
	ItemConflict            = "conflict"
	ItemProposal            = "proposal"
	ItemFlaggedFromPhone    = "flagged_from_iphone"
	ItemConfirmFromPhone    = "confirm_from_iphone"
	ItemDejaVu              = "deja_vu"
	ItemInstructionConflict = "instruction_conflict"
	ItemRefutationRederived = "refutation_rederived"
)

// Item sections.
const (
	SectionNeedsYou = "needs_you"
	SectionLater    = "later"
	SectionResolved = "resolved"
)

// Held reasons.
const (
	HeldBudget     = "attention_budget"
	HeldQuietStart = "quiet_start"
)

// Item is one Today item.
type Item struct {
	ID          string        `json:"id"`
	RepoID      string        `json:"repo_id"`
	Kind        string        `json:"kind"`
	Section     string        `json:"section"`
	Title       string        `json:"title"`
	SubjectKind string        `json:"subject_kind"`
	SubjectID   string        `json:"subject_id"`
	SubjectPath string        `json:"subject_path"`
	FindingID   string        `json:"finding_id,omitzero"`
	SessionID   string        `json:"session_id,omitzero"`
	Strongest   Evidence      `json:"strongest_evidence"`
	Evidence    []Evidence    `json:"evidence"`
	Suggestion  string        `json:"suggestion,omitzero"`
	Actions     []string      `json:"actions"`
	CreatedAt   time.Time     `json:"created_at"`
	HeldReason  string        `json:"held_reason,omitzero"`
	ResolvedAt  time.Time     `json:"resolved_at,omitzero"`
	ResolvedBy  string        `json:"resolved_by,omitzero"` // auto, user
	FromDevice  string        `json:"from_device,omitzero"`
	AI          *AIHypothesis `json:"ai,omitzero"`
	AIPending   bool          `json:"ai_pending,omitzero"`
}

// TodaySummary is the headline and counts of one repo's Today (and the all-repositories view when RepoID is "").
type TodaySummary struct {
	RepoID       string `json:"repo_id"`
	Headline     string `json:"headline"`
	NeedsYou     int    `json:"needs_you"`
	Held         int    `json:"held"`
	Resolved     int    `json:"resolved_week"`
	ResolvedAuto int    `json:"resolved_auto"`
	Empty        bool   `json:"empty"`
	EmptyCopy    string `json:"empty_copy,omitzero"`
	AIOffNote    string `json:"ai_off_note,omitzero"`
	QuietBanner  string `json:"quiet_banner,omitzero"`
}

// Notification categories (APP_DESIGN 4.12).
const (
	NoteSourceOfTruth = "source_of_truth_high"
	NoteDocDebt       = "session_doc_debt"
	NoteDejaVu        = "deja_vu"
	NoteDailySummary  = "daily_summary"
)

// Notification is one notification the demo can show.
type Notification struct {
	ID       string    `json:"id"`
	RepoID   string    `json:"repo_id,omitzero"`
	Category string    `json:"category"`
	Title    string    `json:"title"`
	Body     string    `json:"body"`
	At       time.Time `json:"at"`
	Level    string    `json:"interruption_level"` // active, passive
	ItemID   string    `json:"item_id,omitzero"`
	RuleKey  string    `json:"rule_key,omitzero"`
}
