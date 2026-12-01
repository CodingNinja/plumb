package judge_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/judge"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/lists"
	"plumb.app/backend/internal/store"
)

// watchHarness serves the judgment ops and the list ops together, so a test can switch a watch and read the decision.
type watchHarness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	user gen.Principal
	n    int
}

const adr12 = "adr:0012" // fixture: accepted, with a rejected option ("One SQLite file per fleet")

func newWatchHarness(t *testing.T) *watchHarness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, f := range judge.Contributions() {
		contribs = append(contribs, f())
	}
	for _, f := range lists.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := server.LocalOwner("tester")
	return &watchHarness{t: t, env: env, cat: cat, user: user}
}

func (h *watchHarness) run(p *gen.Principal, method string, params map[string]any, out any) error {
	h.t.Helper()
	h.n++
	if strings.HasPrefix(method, "decisions.set") {
		params["_meta"] = map[string]any{"idempotency_key": fmt.Sprintf("w-%d", h.n)}
		params["repo_id"] = h.env.Repo.ID().String()
	} else {
		params["scope"] = map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "default"}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

func (h *watchHarness) get(key string) gen.DecisionsGetResult {
	h.t.Helper()
	var res gen.DecisionsGetResult
	if err := h.run(&h.user, gen.MethodDecisionsGet, map[string]any{"key": key}, &res); err != nil {
		h.t.Fatalf("decisions.get %s: %v", key, err)
	}
	if err := res.Validate(); err != nil {
		h.t.Fatalf("decisions.get %s: %v", key, err)
	}
	return res
}

func (h *watchHarness) setWatch(params map[string]any) (gen.DecisionsSetWatchResult, error) {
	h.t.Helper()
	params["key"] = adr12
	var res gen.DecisionsSetWatchResult
	err := h.run(&h.user, gen.MethodDecisionsSetWatch, params, &res)
	return res, err
}

// tripwiresSet is decisions.list's count of the watches that are on, for adr:0012.
func (h *watchHarness) tripwiresSet() int64 {
	h.t.Helper()
	var res gen.DecisionsListResult
	if err := h.run(&h.user, gen.MethodDecisionsList, map[string]any{"limit": 200}, &res); err != nil {
		h.t.Fatal(err)
	}
	for _, d := range res.Decisions {
		if d.Key == adr12 {
			return d.TripwiresSet
		}
	}
	h.t.Fatalf("decisions.list has no %s", adr12)
	return 0
}

func watchesOn(ws []gen.DecisionWatch) int64 {
	var n int64
	for _, w := range ws {
		if w.On {
			n++
		}
	}
	return n
}

// TestDecisionWatchesRoundTrip covers dw-01: decisions.get lists the watches Plumb suggested for an accepted decision
// (each with plain words, on); decisions.setWatch switches one off and on again, and adds one from a phrase; the
// count decisions.list shows follows; undo takes a switch back.
func TestDecisionWatchesRoundTrip(t *testing.T) {
	h := newWatchHarness(t)
	got := h.get(adr12)
	if len(got.Watches) == 0 {
		t.Fatalf("%s has a rejected option, so Plumb should suggest watches, got none", adr12)
	}
	for _, w := range got.Watches {
		if w.ID == "" || w.Text == "" || w.Source != gen.DecisionWatchSourceSuggested || !w.On || w.Hits == nil {
			t.Errorf("suggested watch %+v: want an id, text, source suggested, on, and a (possibly empty) hit list", w)
		}
	}
	// The same decision gives the same watch ids again (they are stable).
	again := h.get(adr12)
	for i := range got.Watches {
		if got.Watches[i].ID != again.Watches[i].ID {
			t.Errorf("watch %d id changed between reads: %s then %s", i, got.Watches[i].ID, again.Watches[i].ID)
		}
	}
	onBefore := watchesOn(got.Watches)
	if n := h.tripwiresSet(); n != onBefore {
		t.Errorf("decisions.list tripwires_set = %d, decisions.get has %d watches on", n, onBefore)
	}

	// Switch the first watch off: the answer names it, the read shows it off with no hits, the count drops by one.
	first := got.Watches[0]
	off, err := h.setWatch(map[string]any{"watch_id": first.ID, "on": false})
	if err != nil {
		t.Fatal(err)
	}
	if err := off.Validate(); err != nil {
		t.Fatal(err)
	}
	if off.Watch.ID != first.ID || off.Watch.On || len(off.Judgment.Applied) != 1 ||
		off.Judgment.Applied[0].TargetKind != gen.JudgmentTargetWatch || off.Judgment.Applied[0].Effect != "switched_off" {
		t.Fatalf("switch off answered %+v", off)
	}
	after := h.get(adr12)
	for _, w := range after.Watches {
		if w.ID == first.ID && (w.On || w.HitCount != 0 || len(w.Hits) != 0) {
			t.Errorf("a watch that is off still shows on or hits: %+v", w)
		}
	}
	if n := watchesOn(after.Watches); n != onBefore-1 || h.tripwiresSet() != onBefore-1 {
		t.Errorf("watches on after switching one off = %d (list %d), want %d", n, h.tripwiresSet(), onBefore-1)
	}

	// Undo brings it back on.
	undone, err := h.run0(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": off.Judgment.JudgmentID})
	if err != nil {
		t.Fatalf("undo of a watch switch: %v", err)
	}
	_ = undone
	if n := watchesOn(h.get(adr12).Watches); n != onBefore {
		t.Errorf("watches on after undo = %d, want %d", n, onBefore)
	}

	// Switching the same watch off twice with the same answer is harmless; switching on after off works.
	if _, err := h.setWatch(map[string]any{"watch_id": first.ID, "on": false}); err != nil {
		t.Fatal(err)
	}
	on, err := h.setWatch(map[string]any{"watch_id": first.ID, "on": true})
	if err != nil {
		t.Fatal(err)
	}
	if !on.Watch.On || on.Judgment.Applied[0].Effect != "switched_on" {
		t.Fatalf("switch on answered %+v", on)
	}

	// A watch of the person's own, from words: it appears after the suggested ones, marked as the person's.
	added, err := h.setWatch(map[string]any{"phrase": "  Kubernetes  ", "on": true})
	if err != nil {
		t.Fatal(err)
	}
	if added.Watch.Source != gen.DecisionWatchSourcePerson || added.Watch.Kind != "package" || added.Watch.Pattern != "kubernetes" || !added.Watch.On {
		t.Fatalf("a phrase watch = %+v, want a person's package watch for kubernetes", added.Watch)
	}
	var found bool
	for _, w := range h.get(adr12).Watches {
		if w.ID == added.Watch.ID {
			found = w.On && w.Source == gen.DecisionWatchSourcePerson
		}
	}
	if !found {
		t.Error("decisions.get does not list the watch the person added")
	}
	// The same words give the same watch, not a second one.
	dup, err := h.setWatch(map[string]any{"phrase": "kubernetes", "on": true})
	if err != nil || dup.Watch.ID != added.Watch.ID {
		t.Errorf("the same phrase again = %+v, %v; want the same watch id", dup.Watch, err)
	}
}

func (h *watchHarness) run0(method string, params map[string]any) (*gen.JudgmentResult, error) {
	h.t.Helper()
	h.n++
	params["_meta"] = map[string]any{"idempotency_key": fmt.Sprintf("w-%d", h.n)}
	var res gen.JudgmentResult
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	out, err := h.cat.Ops()[method](h.t.Context(), &h.user, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(out)
	return &res, json.Unmarshal(b, &res)
}

// TestSetWatchRefusals: the cases a person can get wrong are refused in the op's own words, and an agent cannot
// switch a watch at all (a watch is the person's choice).
func TestSetWatchRefusals(t *testing.T) {
	h := newWatchHarness(t)
	got := h.get(adr12)
	if len(got.Watches) == 0 {
		t.Skip("no suggested watches to refer to")
	}
	id := got.Watches[0].ID
	inv := gen.PlumbCodeInvalidParams
	cases := []struct {
		name   string
		key    string
		params map[string]any
		code   gen.PlumbCode
	}{
		{"neither id nor phrase", adr12, map[string]any{"on": true}, inv},
		{"both id and phrase", adr12, map[string]any{"watch_id": id, "phrase": "kafka", "on": true}, inv},
		{"phrase too short", adr12, map[string]any{"phrase": "x", "on": true}, inv},
		{"unknown watch id", adr12, map[string]any{"watch_id": "not-a-watch", "on": false}, gen.PlumbCodeNotFound},
		{"unknown decision", "adr:9999", map[string]any{"watch_id": id, "on": false}, gen.PlumbCodeNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var res gen.DecisionsSetWatchResult
			params := c.params
			params["key"] = c.key
			err := h.run(&h.user, gen.MethodDecisionsSetWatch, params, &res)
			if err == nil {
				t.Fatalf("accepted: %+v", res)
			}
			switch c.code {
			case gen.PlumbCodeNotFound:
				if plumbCode(err) != gen.PlumbCodeNotFound && !errors.Is(err, store.ErrNotFound) {
					t.Errorf("err = %v, want not_found", err)
				}
			default:
				if !errors.Is(err, gen.ErrInvalidParams) {
					t.Errorf("err = %v, want invalid_params", err)
				}
			}
		})
	}

	// The 9th watch of the person's own on one decision is refused (8 allowed); an old one can still be switched.
	for i := range 8 {
		if _, err := h.setWatch(map[string]any{"phrase": fmt.Sprintf("my own words %d", i), "on": true}); err != nil {
			t.Fatalf("own watch %d: %v", i+1, err)
		}
	}
	if _, err := h.setWatch(map[string]any{"phrase": "one phrase too many", "on": true}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Errorf("the 9th own watch: %v, want invalid_params", err)
	}
	if _, err := h.setWatch(map[string]any{"phrase": "my own words 0", "on": false}); err != nil {
		t.Errorf("switching an existing own watch at the limit: %v", err)
	}

	// An agent is refused (the op is human only).
	agent := h.user
	agent.Kind = gen.PrincipalKindAgent
	agent.ActingFor = h.user.SubjectID
	var res gen.DecisionsSetWatchResult
	err := h.run(&agent, gen.MethodDecisionsSetWatch, map[string]any{"key": adr12, "watch_id": id, "on": false}, &res)
	if !errors.Is(err, dispatch.ErrForbidden) {
		t.Errorf("an agent switching a watch: %v, want forbidden", err)
	}
}
