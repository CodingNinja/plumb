package topology

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// refFormat is the for-each-ref format of decisions/m2-08-for-each-ref-format.md: git 2.40 has no -z for
// for-each-ref, and neither NUL nor newline can occur in a ref name.
const refFormat = "--format=%(refname)%00%(objectname)%00%(upstream)%00%(*objectname)%0a"

// originHead is the symbolic ref that names a remote's default branch.
const originHead = "refs/remotes/origin/HEAD"

// RefReader lists refs and reads origin/HEAD.
type RefReader struct {
	Runner   contract.Runner
	Worktree string // absolute path of any worktree, or of a bare repository
}

// Refs returns every branch, remote-tracking branch and tag, in git's order (by ref name). Annotated tags report
// the commit they peel to.
func (r RefReader) Refs(ctx context.Context) ([]repo.Ref, error) {
	inv := contract.Invocation{
		Worktree: r.Worktree,
		Args:     []string{"for-each-ref", refFormat, "refs/heads", "refs/remotes", "refs/tags"},
	}
	var refs []repo.Ref
	for rec, err := range r.Runner.Records(ctx, inv, '\n') {
		if err != nil {
			return nil, err
		}
		if len(rec) == 0 {
			continue // for-each-ref adds its own newline after the format's
		}
		ref, err := parseRef(rec)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

func parseRef(rec []byte) (repo.Ref, error) {
	f := bytes.Split(rec, []byte{0})
	if len(f) != 4 {
		return repo.Ref{}, fmt.Errorf("topology: for-each-ref record has %d fields, want 4: %q", len(f), rec)
	}
	name := string(f[0])
	kind, ok := refKind(name)
	if !ok {
		return repo.Ref{}, fmt.Errorf("topology: for-each-ref returned %q outside heads, remotes and tags", name)
	}
	hex := string(f[1])
	if peeled := string(f[3]); peeled != "" {
		hex = peeled
	}
	oid, err := core.ParseObjectID(hex)
	if err != nil {
		return repo.Ref{}, fmt.Errorf("topology: ref %s: %w", name, err)
	}
	return repo.Ref{Name: name, OID: oid, Kind: kind, Upstream: string(f[2])}, nil
}

func refKind(name string) (repo.RefKind, bool) {
	switch {
	case strings.HasPrefix(name, "refs/heads/"):
		return repo.RefBranch, true
	case strings.HasPrefix(name, "refs/remotes/"):
		return repo.RefRemote, true
	case strings.HasPrefix(name, "refs/tags/"):
		return repo.RefTag, true
	default:
		return "", false
	}
}

// OriginHead returns the ref origin/HEAD points to (for example "refs/remotes/origin/main"). ok is false when
// origin/HEAD does not exist or is not symbolic: that is no default branch, not an error.
func (r RefReader) OriginHead(ctx context.Context) (target string, ok bool, err error) {
	out, err := r.Runner.Run(ctx, contract.Invocation{
		Worktree: r.Worktree,
		Args:     []string{"symbolic-ref", "-q", originHead},
	})
	if err != nil {
		var exit *contract.ExitError
		if errors.As(err, &exit) && (exit.Code == 1 || exit.Code == 128) {
			return "", false, nil
		}
		return "", false, err
	}
	target = strings.TrimSpace(string(out.Stdout))
	return target, target != "", nil
}
