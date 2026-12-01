// Package settings is the one schema of Plumb's service settings and their layered resolution (seam 32,
// design/plans/daemon-settings.md): what Plumb indexes and how, owned by plumbd and read and written only through
// plumb.v1 (settings.schema, settings.get, settings.update). App preferences (reader style, editor, …) are not here:
// the app keeps those in UserDefaults. The notification policy settings (notifications.*) are here, not in the app,
// because the daemon applies the caps of APP_DESIGN 4.12: it decides what may be posted, and the app only delivers.
//
// A value is resolved from layers, lowest first: the schema default, the user's stored value (the "file" layer:
// <data>/settings.json for the service, the ledger's repository row for a repository), the environment
// (PLUMB_SETTING_<KEY>), the command line (-setting key=value) and the reserved organisation policy layer
// (<data>/policy.json, never written by Plumb). Environment, flag and policy values lock the key: a change from the
// app would have no effect, so the app shows the value as set elsewhere instead of offering it.
//
// The package is pure: it parses, validates and resolves; callers read and write the layers.
package settings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Scope says what a key applies to.
type Scope string

// The scopes.
const (
	// ScopeService keys apply to the whole service (check interval, log level).
	ScopeService Scope = "service"
	// ScopeRepo keys apply to one repository; each repository has its own value.
	ScopeRepo Scope = "repo"
)

// Kind is a key's value type.
type Kind string

// The kinds. A value of KindBool is a bool, KindInt an int64, KindEnum a string from Key.Values, KindStrings a
// []string, KindTime a time of day as "HH:MM" on the 24-hour clock.
const (
	KindBool    Kind = "bool"
	KindInt     Kind = "int"
	KindEnum    Kind = "enum"
	KindStrings Kind = "string_list"
	KindTime    Kind = "time"
)

// Source says which layer a resolved value came from.
type Source string

// The sources, lowest layer first.
const (
	SourceDefault Source = "default"
	SourceUser    Source = "user"
	SourceEnv     Source = "environment"
	SourceFlag    Source = "flag"
	SourcePolicy  Source = "policy"
)

// Locks reports whether a value from this layer locks the key against changes from the app.
func (s Source) Locks() bool { return s == SourceEnv || s == SourceFlag || s == SourcePolicy }

// Key is one setting.
type Key struct {
	Name  string
	Scope Scope
	Kind  Kind
	// Values are the allowed values of a KindEnum key, in display order.
	Values []string
	// Min and Max bound a KindInt key (inclusive).
	Min, Max int64
	// MaxItems bounds a KindStrings key; each item is at most MaxItemLen bytes and not blank.
	MaxItems int
	// Default is the value when no layer sets one.
	Default any
	// Reindex says a change only takes full effect after the index is updated; settings.update starts that.
	Reindex bool
	// Description says in plain words what the key does and what a change means, for the person reading Settings.
	// Optional: keys added before fp-c4 have none yet.
	Description string
}

// The key names.
const (
	// Repository: what Plumb indexes.
	IndexWorktrees  = "index.worktrees"
	IndexBranches   = "index.branches"
	IndexRecentDays = "index.recent_days"
	IndexRecentMax  = "index.recent_max"
	IndexPinned     = "index.pinned"
	IndexOthers     = "index.others"
	// IndexWorktreeDays and IndexWorktreeMax cap "recently active" worktrees on their own (indexing-limits.md 4.1,
	// decisions/fp-40a-indexing-limits.md): active in the last 7 days, at most 8, so a repository with hundreds of
	// agent worktrees keeps an eager set near 18 (8 worktrees + 8 branches + the open checkout and default branch).
	IndexWorktreeDays = "index.worktree_recent_days"
	IndexWorktreeMax  = "index.worktree_recent_max"
	// IndexHistory is how much commit history Plumb indexes: HistoryAuto (all history up to 20,000 commits, else
	// the last 12 months clamped to 5,000-50,000 commits), HistoryAll, or a window in days. Read by the history
	// walker (fp-40d) through snapshots.HistoryWindowOf. An organisation caps it by setting it in policy.json,
	// which locks the key (question 5).
	IndexHistory = "index.history"
	// IndexHistoryEdge is reserved: the edge of history is fixed (set at the first index, it only moves back when
	// the person asks for earlier history) and "fixed" is its one value. It exists so the policy layer and a
	// later release can extend it without a schema change.
	IndexHistoryEdge = "index.history_edge"
	// Repository: files.
	FilesSkipFolders  = "files.skip_folders"
	FilesMaxKnowledge = "files.max_knowledge_mb"
	FilesMaxSource    = "files.max_source_mb"
	// Service.
	ServiceCheckInterval = "service.check_interval_min"
	ServiceLogLevel      = "service.log_level"
	// ServerPeerCheck is how strictly the local door checks that the app talking to Plumb is signed by the same
	// developer (fp-57).
	ServerPeerCheck = "server.peer_check"
	// ChecksOff lists the checks the user has turned off, by rule name without version ("integrity.broken_link").
	// The findings service leaves their findings out of lists and counts, whatever their severity: users decide,
	// packs never may (seam 60).
	ChecksOff = "checks.off"
	// On-device AI (m89-01): AIEnabled is the whole service's switch, AIRepoEnabled one repository's. Off means
	// nothing is queued and no AI result is shown; every screen keeps its deterministic data. Either only takes
	// effect while Apple Intelligence is on in macOS (the Mac app's worker reports when it is not).
	AIEnabled     = "ai.enabled"
	AIRepoEnabled = "ai.repo_enabled"
	// Notifications (APP_DESIGN 4.12, Settings › Notifications). NotificationsEnabled is the master switch: off until
	// the person accepts the day-2 offer, and nothing is posted while it is off. The daily summary is posted at
	// NotificationsSummaryTime (local time), and only when something changed if NotificationsSummaryOnlyIfChanged.
	// The three alert keys turn each real-time category on or off; the caps (2 per repository a day, 4 in all) are
	// fixed, not settings. NotificationsMuted silences one repository: its events wait in Today.
	NotificationsEnabled              = "notifications.enabled"
	NotificationsSummaryTime          = "notifications.summary_time"
	NotificationsSummaryOnlyIfChanged = "notifications.summary_only_if_changed"
	// NotificationsAlertSourceOfTruth: a source of truth or an agent instruction file broke (category 1).
	NotificationsAlertSourceOfTruth = "notifications.alerts.source_of_truth"
	// NotificationsAlertSessionDocDebt: an agent session ended leaving authoritative docs out of date (category 2).
	NotificationsAlertSessionDocDebt = "notifications.alerts.session_doc_debt"
	// NotificationsAlertDejaVu: an agent proposed an option that was rejected before (category 3).
	NotificationsAlertDejaVu = "notifications.alerts.deja_vu"
	NotificationsMuted       = "notifications.muted"
	// AgentsDiscoverTranscripts lets Session review list this repository's recent Claude Code session files
	// (APP_DESIGN 4.5.22, 12.8). Off by default: Plumb never looks at transcripts unless the person turns this on
	// or imports one. Local only; it lists files and reads none until one is imported.
	AgentsDiscoverTranscripts = "agents.discover_transcripts"

	// Privacy and Advanced (fp-c4, APP_DESIGN 4.5.21; enforced by fp-50a and fp-50d). All off by default: Plumb
	// sends nothing and checks nothing over the network unless the person turns it on, per repository.
	// PrivacyLinkChecking lets Plumb check that web links in documents still open (the only network use besides
	// the person's own agents); PrivacyRemoteImages lets documents show pictures from the web; PrivacyPrivateMode
	// stops Plumb recording what it did (activity, receipts) for this repository.
	PrivacyLinkChecking = "privacy.link_checking"
	PrivacyRemoteImages = "privacy.remote_images"
	PrivacyPrivateMode  = "privacy.private_mode"
	// AgentsAccess is what the person's agents may do through Plumb in this repository: read and propose changes,
	// read only, or nothing (Plumb is hidden from them).
	AgentsAccess = "agents.access"
	// On-device AI controls (fp-54, APP_DESIGN 13.2). AIOnDeviceOnly keeps every AI task on this Mac. AIQueueWhenUnavailable
	// says what happens to a task while the model is not ready: wait in the queue, or skip it. The AITask* keys
	// turn each kind of task on or off; AIEnabled and AIRepoEnabled still switch the whole of AI off.
	AIOnDeviceOnly         = "ai.on_device_only"
	AIQueueWhenUnavailable = "ai.queue_when_unavailable"
	AITaskClassify         = "ai.task.classify"
	AITaskSummaries        = "ai.task.summaries"
	AITaskChangeExplain    = "ai.task.change_explanations"
	AITaskDuplicates       = "ai.task.duplicates"
	AITaskClaimJudgement   = "ai.task.claim_judgement"
	AITaskDecisionExtract  = "ai.task.decision_extraction"
)

// Values of AgentsAccess.
const (
	AgentsReadPropose = "read_propose"
	AgentsReadOnly    = "read_only"
	AgentsHidden      = "hidden"
)

// Values of AIQueueWhenUnavailable.
const (
	AIQueue = "queue"
	AISkip  = "skip"
)

// Values of IndexWorktrees.
const (
	WorktreesAll     = "all"
	WorktreesRecent  = "recent"
	WorktreesCurrent = "current"
	WorktreesNone    = "none"
)

// Values of IndexBranches.
const (
	BranchesAll     = "all"
	BranchesRecent  = "recent"
	BranchesDefault = "default"
)

// Values of IndexHistory: automatic, all history, or a window in days (about 6 months, 1 year, 2 years).
const (
	HistoryAuto = "auto"
	HistoryAll  = "all"
	History6Mo  = "182"
	History1Yr  = "365"
	History2Yr  = "730"
)

// HistoryEdgeFixed is the one value of IndexHistoryEdge.
const HistoryEdgeFixed = "fixed"

// Values of IndexOthers.
const (
	OthersOnDemand = "on_demand"
	OthersNever    = "never"
)

// Values of ServerPeerCheck.
const (
	PeerCheckOff    = "off"
	PeerCheckWarn   = "warn"
	PeerCheckStrict = "strict"
)

// Values of ServiceLogLevel.
const (
	LogDebug = "debug"
	LogInfo  = "info"
	LogWarn  = "warn"
	LogError = "error"
)

// MaxItemLen bounds one item of a KindStrings value.
const MaxItemLen = 1024

// DefaultSkipFolders are the folders every repository skips unless the user changes the list (APP_DESIGN §4.5.21).
var DefaultSkipFolders = []string{"node_modules", ".build", "DerivedData", "build", "dist", "target", ".venv", "Pods", "vendor"}

var schema = []Key{
	{Name: IndexWorktrees, Scope: ScopeRepo, Kind: KindEnum, Values: []string{WorktreesAll, WorktreesRecent, WorktreesCurrent, WorktreesNone}, Default: WorktreesRecent, Reindex: true},
	{Name: IndexBranches, Scope: ScopeRepo, Kind: KindEnum, Values: []string{BranchesAll, BranchesRecent, BranchesDefault}, Default: BranchesRecent, Reindex: true},
	{Name: IndexRecentDays, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 365, Default: int64(14), Reindex: true},
	{Name: IndexRecentMax, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 200, Default: int64(8), Reindex: true},
	{Name: IndexPinned, Scope: ScopeRepo, Kind: KindStrings, MaxItems: 200, Default: []string{}, Reindex: true},
	{Name: IndexOthers, Scope: ScopeRepo, Kind: KindEnum, Values: []string{OthersOnDemand, OthersNever}, Default: OthersOnDemand},
	{Name: IndexWorktreeDays, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 365, Default: int64(7), Reindex: true},
	{Name: IndexWorktreeMax, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 200, Default: int64(8), Reindex: true},
	{Name: IndexHistory, Scope: ScopeRepo, Kind: KindEnum, Values: []string{HistoryAuto, History6Mo, History1Yr, History2Yr, HistoryAll}, Default: HistoryAuto, Reindex: true},
	{Name: IndexHistoryEdge, Scope: ScopeRepo, Kind: KindEnum, Values: []string{HistoryEdgeFixed}, Default: HistoryEdgeFixed},
	{Name: FilesSkipFolders, Scope: ScopeRepo, Kind: KindStrings, MaxItems: 200, Default: slices.Clone(DefaultSkipFolders), Reindex: true},
	{Name: FilesMaxKnowledge, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 64, Default: int64(5), Reindex: true},
	{Name: FilesMaxSource, Scope: ScopeRepo, Kind: KindInt, Min: 1, Max: 64, Default: int64(2), Reindex: true},
	{Name: ServiceCheckInterval, Scope: ScopeService, Kind: KindInt, Min: 1, Max: 1440, Default: int64(10)},
	{Name: ServiceLogLevel, Scope: ScopeService, Kind: KindEnum, Values: []string{LogDebug, LogInfo, LogWarn, LogError}, Default: LogInfo},
	{Name: ServerPeerCheck, Scope: ScopeService, Kind: KindEnum, Values: []string{PeerCheckOff, PeerCheckWarn, PeerCheckStrict}, Default: PeerCheckWarn,
		Description: "Whether Plumb checks that the apps talking to it are signed by the same developer. Warn: note it in the log and carry on. Strict: refuse apps that are not. Off: don't check. Takes effect when Plumb restarts."},
	{Name: ChecksOff, Scope: ScopeService, Kind: KindStrings, MaxItems: 500, Default: []string{}},
	{Name: AIEnabled, Scope: ScopeService, Kind: KindBool, Default: true},
	{Name: AIRepoEnabled, Scope: ScopeRepo, Kind: KindBool, Default: true},
	{Name: NotificationsEnabled, Scope: ScopeService, Kind: KindBool, Default: false},
	{Name: NotificationsSummaryTime, Scope: ScopeService, Kind: KindTime, Default: "09:00"},
	{Name: NotificationsSummaryOnlyIfChanged, Scope: ScopeService, Kind: KindBool, Default: true},
	{Name: NotificationsAlertSourceOfTruth, Scope: ScopeService, Kind: KindBool, Default: true},
	{Name: NotificationsAlertSessionDocDebt, Scope: ScopeService, Kind: KindBool, Default: true},
	{Name: NotificationsAlertDejaVu, Scope: ScopeService, Kind: KindBool, Default: true},
	{Name: NotificationsMuted, Scope: ScopeRepo, Kind: KindBool, Default: false},
	{Name: AgentsDiscoverTranscripts, Scope: ScopeRepo, Kind: KindBool, Default: false},
	{Name: PrivacyLinkChecking, Scope: ScopeRepo, Kind: KindBool, Default: false,
		Description: "Check that the web links in your documents still open. Off: Plumb never contacts a website. On: it visits each link and sends nothing else about you or your files."},
	{Name: PrivacyRemoteImages, Scope: ScopeRepo, Kind: KindBool, Default: false,
		Description: "Show pictures that live on the web inside your documents. Off: they appear as a placeholder, so no website learns that you opened the document."},
	{Name: PrivacyPrivateMode, Scope: ScopeRepo, Kind: KindBool, Default: false,
		Description: "Stop Plumb keeping a record of what it and your agents did in this repository. Turn on for work you don't want a history of; your documents and decisions are not affected."},
	{Name: AgentsAccess, Scope: ScopeRepo, Kind: KindEnum, Values: []string{AgentsReadPropose, AgentsReadOnly, AgentsHidden}, Default: AgentsReadPropose,
		Description: "What your AI agents may do with this repository through Plumb. Read and propose: look things up and suggest changes you approve. Read only: look things up. Hidden: Plumb shows them nothing."},
	{Name: AIOnDeviceOnly, Scope: ScopeRepo, Kind: KindBool, Default: true,
		Description: "Keep every AI task on this Mac. On: your documents never leave it. Plumb has no other kind of AI today, so this stays on."},
	{Name: AIQueueWhenUnavailable, Scope: ScopeService, Kind: KindEnum, Values: []string{AIQueue, AISkip}, Default: AIQueue,
		Description: "What to do with an AI task while the Mac's AI isn't ready. Queue: wait and do it later. Skip: don't do it; the screen shows what Plumb found without AI."},
	{Name: AITaskClassify, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI sort documents by what they are for (a decision, a plan, a how-to)."},
	{Name: AITaskSummaries, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI write a one-line summary of each document."},
	{Name: AITaskChangeExplain, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI explain in plain words what a change to a document means."},
	{Name: AITaskDuplicates, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI notice documents that say the same thing twice."},
	{Name: AITaskClaimJudgement, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI judge whether a statement in a document is still true. It only suggests; you decide."},
	{Name: AITaskDecisionExtract, Scope: ScopeService, Kind: KindBool, Default: true,
		Description: "Let AI find decisions written down in your documents and offer to record them."},
}

// Schema returns every key, in display order. The slice is a copy.
func Schema() []Key {
	out := slices.Clone(schema)
	for i := range out {
		out[i].Default = cloneValue(out[i].Default)
	}
	return out
}

// Lookup returns the key with this name.
func Lookup(name string) (Key, bool) {
	for _, k := range schema {
		if k.Name == name {
			k.Default = cloneValue(k.Default)
			return k, true
		}
	}
	return Key{}, false
}

// KeysOf returns the keys of one scope, in display order.
func KeysOf(s Scope) []Key {
	return slices.DeleteFunc(Schema(), func(k Key) bool { return k.Scope != s })
}

// Validate checks v (bool, an integer, string or []string) against the key and returns it normalised: integers as
// int64, string lists trimmed, de-duplicated and in the given order.
func (k *Key) Validate(v any) (any, error) {
	switch k.Kind {
	case KindBool:
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case KindInt:
		n, ok := asInt(v)
		if !ok {
			break
		}
		if n < k.Min || n > k.Max {
			return nil, fmt.Errorf("settings: %s must be between %d and %d (got %d)", k.Name, k.Min, k.Max, n)
		}
		return n, nil
	case KindEnum:
		s, ok := v.(string)
		if !ok {
			break
		}
		if !slices.Contains(k.Values, s) {
			return nil, fmt.Errorf("settings: %s must be one of %s (got %q)", k.Name, strings.Join(k.Values, ", "), s)
		}
		return s, nil
	case KindTime:
		s, ok := v.(string)
		if !ok {
			break
		}
		t, ok := ParseTime(s)
		if !ok {
			return nil, fmt.Errorf("settings: %s takes a time as HH:MM on the 24-hour clock, for example 09:00 (got %q)", k.Name, s)
		}
		return t, nil
	case KindStrings:
		items, ok := asStrings(v)
		if !ok {
			break
		}
		out := make([]string, 0, len(items))
		for _, it := range items {
			it = strings.TrimSpace(it)
			if it == "" {
				continue
			}
			if len(it) > MaxItemLen {
				return nil, fmt.Errorf("settings: an item of %s is longer than %d bytes", k.Name, MaxItemLen)
			}
			if !slices.Contains(out, it) {
				out = append(out, it)
			}
		}
		if k.MaxItems > 0 && len(out) > k.MaxItems {
			return nil, fmt.Errorf("settings: %s holds at most %d items (got %d)", k.Name, k.MaxItems, len(out))
		}
		return out, nil
	}
	return nil, fmt.Errorf("settings: %s takes a %s value (got %T)", k.Name, k.Kind, v)
}

// Parse reads a value written as text (the environment and -setting flags): true/false, a decimal integer, an
// enum value, or a comma-separated list.
func (k *Key) Parse(text string) (any, error) {
	text = strings.TrimSpace(text)
	switch k.Kind {
	case KindBool:
		switch strings.ToLower(text) {
		case "true", "1", "yes", "on":
			return true, nil
		case "false", "0", "no", "off":
			return false, nil
		}
		return nil, fmt.Errorf("settings: %s takes true or false (got %q)", k.Name, text)
	case KindInt:
		var n int64
		if _, err := fmt.Sscanf(text, "%d", &n); err != nil || fmt.Sprint(n) != text {
			return nil, fmt.Errorf("settings: %s takes a whole number (got %q)", k.Name, text)
		}
		return k.Validate(n)
	case KindStrings:
		if text == "" {
			return []string{}, nil
		}
		return k.Validate(strings.Split(text, ","))
	default:
		return k.Validate(text)
	}
}

// ParseTime reads a KindTime value: "HH:MM" on the 24-hour clock, 00:00 to 23:59. It also takes one-digit hours
// ("9:00") and answers the normalised form ("09:00").
func ParseTime(s string) (string, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok || len(h) < 1 || len(h) > 2 || len(m) != 2 {
		return "", false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || strings.ContainsAny(h+m, "+-") {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", hh, mm), true
}

func asInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n == float64(int64(n)) {
			return int64(n), true
		}
	}
	return 0, false
}

func asStrings(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return s, true
	case []any:
		out := make([]string, 0, len(s))
		for _, e := range s {
			str, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, str)
		}
		return out, true
	}
	return nil, false
}

func cloneValue(v any) any {
	if s, ok := v.([]string); ok {
		return slices.Clone(s)
	}
	return v
}

// Equal reports whether two normalised values are the same.
func Equal(a, b any) bool {
	as, aok := a.([]string)
	bs, bok := b.([]string)
	if aok || bok {
		return aok && bok && slices.Equal(as, bs)
	}
	return a == b
}
