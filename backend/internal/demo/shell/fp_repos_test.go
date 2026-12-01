package shell

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// repos.scan on the code folder answers six repositories; repos.briefing answers the aha card.
func TestScanBriefingIntegrations(t *testing.T) {
	r := newRig(t, &host.Config{})
	var scan gen.RepoScanResult
	if err := r.call(gen.MethodReposScan, map[string]any{"path": "~/code"}, &scan); err != nil {
		t.Fatal(err)
	}
	added, wt, nogit := 0, 0, 0
	for _, x := range scan.Repos {
		if x.AlreadyAdded {
			added++
		}
		if x.Worktrees == 2 {
			wt++
		}
		if !x.HasGit {
			nogit++
		}
	}
	if len(scan.Repos) != 6 || added != 1 || wt != 1 || nogit != 1 {
		t.Fatalf("scan: %d repos, %d added, %d with 2 worktrees, %d without git", len(scan.Repos), added, wt, nogit)
	}
	var first gen.ReposListResult
	if err := r.call(gen.MethodReposList, map[string]any{}, &first); err != nil {
		t.Fatal(err)
	}
	var b gen.RepoBriefing
	if err := r.call(gen.MethodReposBriefing, map[string]any{"repo_id": first.Repos[0].RepoID}, &b); err != nil {
		t.Fatal(err)
	}
	if b.State != gen.RepoBriefingStateReady || b.Aha == nil || len(b.Strata) == 0 {
		t.Fatalf("briefing: %+v", b)
	}
	var in gen.RepoIntegrations
	if err := r.call(gen.MethodReposIntegrations, map[string]any{"repo_id": first.Repos[0].RepoID}, &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Items) != 4 {
		t.Fatalf("integrations: %d items", len(in.Items))
	}
}
