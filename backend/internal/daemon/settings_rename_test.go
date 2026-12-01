package daemon_test

import (
	"errors"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/daemon/daemontest"
)

// repos.update's host: the new name is trimmed, stored in the ledger (it survives the runtime) and answered; an
// empty or overlong name is refused and changes nothing.
func TestRenameRepoStoresTrimmedNameAndRefusesBadOnes(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ctx := t.Context()
	id := env.Repo.ID().String()
	before := env.Repo.Record().DisplayName

	for _, bad := range []struct {
		name string
		want error
	}{{"   ", repo.ErrDisplayNameEmpty}, {strings.Repeat("x", repo.MaxDisplayNameLength+1), repo.ErrDisplayNameTooLong}} {
		if _, err := env.Daemon.RenameRepo(ctx, id, bad.name); !errors.Is(err, bad.want) {
			t.Fatalf("RenameRepo(%q) = %v, want %v", bad.name, err, bad.want)
		}
	}
	if got := env.Repo.Record().DisplayName; got != before {
		t.Fatalf("a refused name changed the name to %q", got)
	}

	if _, err := env.Daemon.RenameRepo(ctx, id, "  Team handbook \n"); err != nil {
		t.Fatal(err)
	}
	if got := env.Repo.Record().DisplayName; got != "Team handbook" {
		t.Fatalf("runtime name %q, want %q", got, "Team handbook")
	}
	env = env.Reopen(t)
	if got := env.Repo.Record().DisplayName; got != "Team handbook" {
		t.Fatalf("name after a restart %q, want %q", got, "Team handbook")
	}
	if _, err := env.Daemon.RenameRepo(ctx, "not-a-repo", "x"); err == nil {
		t.Fatal("renaming an unknown repository succeeded")
	}
}
