package attention

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// findingKind returns the item kind of a finding by its rule: a tripwire hit is a déjà vu item, a restated refuted
// inference a Refutation re-derived item, anything else a finding. The key stays "finding:<fingerprint>" so triage
// marks keep their subject.
func findingKind(rule string) string {
	name, _, _ := strings.Cut(rule, "@")
	switch name {
	case ruleTripwire:
		return KindDejaVu
	case ruleRestated:
		return KindRefutation
	default:
		return KindFinding
	}
}

type conflictPayload struct {
	Cluster string   `json:"cluster"`
	Title   string   `json:"title"`
	Docs    []string `json:"docs"`
}

type confirmPayload struct {
	Fingerprint string `json:"fingerprint"`
	Rule        string `json:"rule"`
	Title       string `json:"title"`
	DocID       string `json:"doc_id"`
	Path        string `json:"path,omitzero"`
	Question    string `json:"question"`
}

// extraItems builds the conflict items of contested clusters and the Confirm-from-iPhone items: a companion
// (phone) "historical" state on a live finding of a document with no human state for it. The phone judgment changed
// only that finding's triage; the Mac item asks whether to mark the whole document historical (§10.0).
func extraItems(in *Input, docs map[string]*Doc) ([]Item, error) {
	var out []Item
	for i := range in.Contested {
		c := &in.Contested[i]
		title := "Competing sources of truth: " + c.Label
		payload, err := json.Marshal(conflictPayload{Cluster: c.Key, Title: title, Docs: slices.Clone(c.Docs)})
		if err != nil {
			return nil, fmt.Errorf("attention: payload of conflict %s: %w", c.Key, err)
		}
		w, sev := WeightConflict, engine.Medium
		if c.High {
			w, sev = WeightConflictHigh, engine.High
		}
		out = append(out, Item{
			Key: ConflictPrefix + c.Key, Kind: KindConflict, Severity: sev, CreatedAt: in.AsOf, Payload: string(payload),
			Priority: Priority(w, DefaultAuthority, "", DecayNeutral, 1), Day: in.Today, always: c.High,
		})
	}
	human := map[string]bool{}
	phone := map[string]bool{}
	for _, s := range in.Ledger.Rows().FindingStates {
		switch s.ActorKind {
		case "human":
			human[s.Fingerprint] = true
		case "companion":
			if s.State == "historical" {
				phone[s.Fingerprint] = true
			}
		}
	}
	for i := range in.Findings {
		f := &in.Findings[i]
		fp := f.LedgerFingerprint
		if fp == "" {
			fp = f.Fingerprint
		}
		if f.Suppressed || f.DocID == "" || !phone[fp] || human[fp] {
			continue
		}
		path := f.SubjectPath
		if d := docs[f.DocID]; d != nil {
			path = d.Path
		}
		payload, err := json.Marshal(confirmPayload{
			Fingerprint: f.Fingerprint, Rule: f.Rule, Title: f.Title, DocID: f.DocID, Path: path,
			Question: fmt.Sprintf("Mark %s Historical? You marked its finding Historical on your iPhone.", path),
		})
		if err != nil {
			return nil, fmt.Errorf("attention: payload of confirm %s: %w", f.Fingerprint, err)
		}
		authority, intentName := DefaultAuthority, ""
		if d := docs[f.DocID]; d != nil {
			authority, intentName = d.Authority, d.Intent
		}
		out = append(out, Item{
			Key: ConfirmPrefix + f.Fingerprint, Kind: KindConfirm, CreatedAt: in.AsOf, Payload: string(payload),
			Priority: Priority(WeightConfirm, authority, intentName, decayOf(in, f.DocID), 1), Day: in.Today,
		})
	}
	return out, nil
}

// applyBudget partitions the items (already sorted by priority, then key) into needs_you and later and writes the
// partition into each payload: "list", "day" (the local calendar day, YYYY-MM-DD) and, during the quiet start,
// "held_by_quiet_start".
//
// Rules (§10.12): every critical or high item is shown; per local day, the highest-priority BudgetNonCritical other
// items are shown and the rest are Later. "New" is a property of the item itself, never of run history: an item
// belongs to the local day of its own commit (Today when unknown or in the future), so a cold rebuild gives the same
// partition as an incremental run. Items older than BudgetWindowDays are Later. During the quiet start only
// observed high/critical findings and session receipts are shown; everything else is held (list later) and counted
// by HeldCount for the banner.
func applyBudget(in *Input, items []Item) ([]Item, error) {
	used := map[int]int{}
	for i := range items {
		it := &items[i]
		day := it.Day
		if day <= 0 || day > in.Today {
			day = in.Today
		}
		it.Day = day
		list, held := ListLater, false
		switch {
		case in.QuietDay > 0:
			if it.quietOK || it.Kind == KindSession {
				list = ListNeedsYou
			} else {
				held = true
			}
		case it.always || it.Kind == KindSession:
			list = ListNeedsYou
		case in.Today-day < BudgetWindowDays && used[day] < BudgetNonCritical:
			used[day]++
			list = ListNeedsYou
		}
		p, err := withPartition(it.Payload, list, DayKey(day), held)
		if err != nil {
			return nil, fmt.Errorf("attention: partition of %s: %w", it.Key, err)
		}
		it.Payload = p
	}
	return items, nil
}

// withPartition adds the partition fields to a JSON object payload; keys come out sorted, so it is deterministic.
func withPartition(payload, list, day string, held bool) (string, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return "", err
	}
	m["list"], m["day"] = list, day
	if held {
		m["held_by_quiet_start"] = true
	}
	b, err := json.Marshal(m, json.Deterministic(true))
	return string(b), err
}

// HeldCount is the number of items the quiet start holds back, for the banner ("184 findings are waiting").
func HeldCount(items []Item) int {
	n := 0
	for i := range items {
		if IsHeld(items[i].Payload) {
			n++
		}
	}
	return n
}

// IsHeld reports whether an item's payload says the quiet start holds it back (the partition withPartition wrote).
func IsHeld(payload string) bool { return strings.Contains(payload, `"held_by_quiet_start":true`) }

// DayNumber returns the day number (days since 1970-01-01) of a civil date.
func DayNumber(year, month, day int) int {
	y := year
	if month <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	mp := (month + 9) % 12
	doy := (153*mp+2)/5 + day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// DayKey formats a day number as "YYYY-MM-DD".
func DayKey(n int) string {
	z := n + 719468
	era := z / 146097
	if z < 0 {
		era = (z - 146096) / 146097
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
