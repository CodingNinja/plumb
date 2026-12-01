package objects

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/testsupport"
)

func TestTelltaleTreeIndexAndContents(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	target := realTarget(t, dir)
	head := headCommit(t, dir)

	want := lines(testsupport.ScratchGit(t, dir, "ls-tree", "-r", "--full-tree", "HEAD"))
	var entries []repo.TreeEntry
	for e, err := range NewTreeLister(target, false).List(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if len(entries) != len(want) || len(entries) == 0 {
		t.Fatalf("TreeLister gave %d entries, git ls-tree %d", len(entries), len(want))
	}
	for i, e := range entries {
		if !strings.HasPrefix(want[i], "100") && !strings.HasPrefix(want[i], "120") && !strings.HasPrefix(want[i], "160") {
			t.Fatalf("unexpected ls-tree line %q", want[i])
		}
		if !strings.Contains(want[i], e.Path.String()) || e.Size < 0 && e.Mode != repo.ModeGitlink {
			t.Fatalf("entry %d %+v does not match %q", i, e, want[i])
		}
	}

	reader := NewReader(t.Context(), target, ReaderOptions{})
	defer reader.Close()
	checked := 0
	for _, e := range entries {
		if e.Mode != repo.ModeFile || checked == 6 {
			continue
		}
		blob, avail, err := reader.ReadBlob(t.Context(), e.Blob)
		if err != nil || avail != repo.Present {
			t.Fatalf("ReadBlob %s: %v %v", e.Path, avail, err)
		}
		if got := gitBlobID(blob.Data, e.Blob.String()); got != e.Blob.String() || blob.Size != e.Size || int64(len(blob.Data)) != e.Size {
			t.Fatalf("%s: content hashes to %s, size %d (tree said %s, %d)", e.Path, got, blob.Size, e.Blob, e.Size)
		}
		info, avail, err := reader.Info(t.Context(), e.Blob)
		if err != nil || avail != repo.Present || info.Type != "blob" || info.Size != e.Size {
			t.Fatalf("Info %s: %+v %v %v", e.Path, info, avail, err)
		}
		checked++
	}
	if checked != 6 {
		t.Fatalf("only %d files round-tripped", checked)
	}

	// The index lists the same tracked paths; this fixture has nothing untracked.
	var tracked []string
	for e, err := range NewIndexLister(target).List(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		if !e.Untracked {
			if e.Stage != 0 || e.Blob.IsZero() && e.Gitlink.IsZero() {
				t.Fatalf("bad staged entry %+v", e)
			}
			tracked = append(tracked, e.Path.String())
		}
	}
	if got := len(lines(testsupport.ScratchGit(t, dir, "ls-files", "-s"))); len(tracked) != got || got != len(entries) {
		t.Fatalf("IndexLister %d tracked, git ls-files %d, tree %d", len(tracked), got, len(entries))
	}
}

func TestReadBlobsManyAcrossFlushes(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	target := realTarget(t, dir)
	var oids []core.ContentOID
	for e, err := range NewTreeLister(target, false).List(t.Context(), headCommit(t, dir)) {
		if err != nil {
			t.Fatal(err)
		}
		if !e.Blob.IsZero() {
			oids = append(oids, e.Blob)
		}
	}
	if len(oids) <= flushEvery {
		t.Skipf("fixture has only %d blobs", len(oids))
	}
	reader := NewReader(t.Context(), target, ReaderOptions{})
	defer reader.Close()
	results, err := reader.ReadBlobs(t.Context(), oids)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range results {
		if r.Availability != repo.Present || gitBlobID(r.Blob.Data, oids[i].String()) != oids[i].String() {
			t.Fatalf("blob %d (%s): %+v", i, oids[i], r.Availability)
		}
	}
}

func TestStatusTelltaleWorktree(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	target := realTarget(t, filepath.Join(root, "telltale-wt-can"))
	report, err := NewStatusReader(target).Read(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	var tracked, untracked []string
	for _, e := range report.Entries {
		if !strings.HasPrefix(e.Path.String(), "docs/") || !strings.HasSuffix(e.Path.String(), ".md") {
			t.Fatalf("not a doc: %+v", e)
		}
		switch e.Kind {
		case repo.StatusTracked:
			if e.Unstaged != repo.Modified || e.Staged != 0 || e.IndexBlob.IsZero() || e.HeadBlob != e.IndexBlob {
				t.Fatalf("expected worktree-modified, got %+v", e)
			}
			tracked = append(tracked, e.Path.String())
		case repo.StatusUntracked:
			untracked = append(untracked, e.Path.String())
		default:
			t.Fatalf("unexpected kind %+v", e)
		}
	}
	if len(report.Entries) != 3 || len(tracked) != 2 || !slices.Equal(untracked, []string{"docs/can/bring-up-notes.md"}) {
		t.Fatalf("want 3 dirty docs (2 modified, 1 new), got tracked %v untracked %v", tracked, untracked)
	}
	if report.Header.Head != "feature/can-decoder" || report.Header.OID.IsZero() || report.Header.Detached {
		t.Fatalf("header %+v", report.Header)
	}
	// The same through the iterator.
	n := 0
	for _, err := range NewStatusReader(target).Entries(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 3 {
		t.Fatalf("Entries gave %d", n)
	}
}

func TestStatusStagedAndConflict(t *testing.T) {
	root := t.TempDir()
	dir, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	g := func(args ...string) {
		testsupport.ScratchGit(t, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@e.x", "-c", "init.defaultBranch=main"}, args...)...)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	g("init", "-q")
	write("a.md", "base\n")
	write("with space.md", "x\n")
	g("add", ".")
	g("commit", "-q", "-m", "base")
	g("checkout", "-q", "-b", "side")
	write("a.md", "side\n")
	g("commit", "-q", "-am", "side")
	g("checkout", "-q", "main")
	write("a.md", "main\n")
	g("commit", "-q", "-am", "main")
	if r := testsupport.ScratchGitRun(t, dir, "-c", "user.name=t", "-c", "user.email=t@e.x", "merge", "side"); r.ExitCode == 0 {
		t.Fatal("expected a conflict")
	}
	write("with space.md", "changed\n")
	write("new file.md", "n\n")
	g("add", "new file.md")
	target := realTarget(t, dir)
	byPath := map[string]repo.StatusEntry{}
	for e, err := range NewStatusReader(target).Entries(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		byPath[e.Path.String()] = e
	}
	if e := byPath["a.md"]; e.Kind != repo.StatusUnmerged || e.FileMode != repo.ModeFile {
		t.Fatalf("a.md: %+v", e)
	}
	if e := byPath["new file.md"]; e.Staged != repo.Added || e.Unstaged != 0 || !e.HeadBlob.IsZero() || e.IndexBlob.IsZero() {
		t.Fatalf("new file.md: %+v", e)
	}
	if e := byPath["with space.md"]; e.Unstaged != repo.Modified {
		t.Fatalf("with space.md: %+v", e)
	}
	idx := map[string][]int{}
	for e, err := range NewIndexLister(target).List(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		idx[e.Path.String()] = append(idx[e.Path.String()], e.Stage)
	}
	if !slices.Equal(idx["a.md"], []int{1, 2, 3}) {
		t.Fatalf("conflict stages %v", idx["a.md"])
	}
}

func TestSparseCheckoutPathsInTreeNotOnDisk(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "sparseCheckout")
	dir := filepath.Join(root, "sparseCheckout")
	target := realTarget(t, dir)
	inTree, onDisk := 0, 0
	for e, err := range NewTreeLister(target, false).List(t.Context(), headCommit(t, dir)) {
		if err != nil {
			t.Fatal(err)
		}
		inTree++
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(e.Path.String()))); err == nil {
			onDisk++
		}
	}
	if inTree != 5 || onDisk != 2 {
		t.Fatalf("tree %d (want 5), disk %d (want 2)", inTree, onDisk)
	}
	// Sparse paths stay in the index (skip-worktree) and are listed, but are not untracked and not dirty.
	report, err := NewStatusReader(target).Read(t.Context(), false)
	if err != nil || len(report.Entries) != 0 {
		t.Fatalf("status: %v %v", report.Entries, err)
	}
}

func TestSHA256Repo(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "sha256Repo")
	dir := filepath.Join(root, "sha256Repo")
	target := realTarget(t, dir)
	head := headCommit(t, dir)
	if head.Algo() != core.HashSHA256 {
		t.Fatalf("fixture is not sha256: %s", head)
	}
	reader := NewReader(t.Context(), target, ReaderOptions{})
	defer reader.Close()
	n := 0
	for e, err := range NewTreeLister(target, false).List(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		blob, avail, err := reader.ReadBlob(t.Context(), e.Blob)
		if err != nil || avail != repo.Present || gitBlobID(blob.Data, e.Blob.String()) != e.Blob.String() {
			t.Fatalf("%s: %v %v", e.Path, avail, err)
		}
		n++
	}
	if want := len(lines(testsupport.ScratchGit(t, dir, "ls-tree", "-r", "--full-tree", "HEAD"))); n != want || n == 0 {
		t.Fatalf("%d entries, git %d", n, want)
	}
	idx := 0
	for e, err := range NewIndexLister(target).List(t.Context()) {
		if err != nil || e.Untracked {
			t.Fatalf("%+v %v", e, err)
		}
		idx++
	}
	if idx != n {
		t.Fatalf("index %d, tree %d", idx, n)
	}
}

func TestPartialCloneNeverFetches(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	log := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	target := realTarget(t, clone)

	// Every blob the history names, from rev-list --all --objects (trees only: no blob is read, no fetch).
	listing, err := target.Runner.Run(t.Context(), target.invocation("rev-list", "--all", "--objects", "--missing=print"))
	if err != nil {
		t.Fatal(err)
	}
	// `?<oid>` lines are the objects git knows are missing; the rest of the lines name commits, trees and
	// present blobs. Without --missing, git 2.40 lazily fetches blobs here.
	var all []core.ContentOID
	missing := map[core.ContentOID]bool{}
	for _, l := range lines(string(listing.Stdout)) {
		id, name, hasName := strings.Cut(l, " ")
		if hasName && name == "" {
			continue
		}
		oid, err := core.ParseContentOID(strings.TrimPrefix(id, "?"))
		if err != nil {
			t.Fatalf("rev-list line %q", l)
		}
		if strings.HasPrefix(id, "?") {
			missing[oid] = true
		}
		if hasName || missing[oid] { // a path: a blob or tree; a commit has none
			all = append(all, oid)
		}
	}
	head := headCommit(t, clone)
	headBlobs := map[core.ContentOID]bool{}
	for e, err := range NewTreeLister(target, true).List(t.Context(), head) {
		if err != nil {
			t.Fatal(err)
		}
		if e.Size != -1 {
			t.Fatalf("partial clone listing carries sizes: %+v", e)
		}
		headBlobs[e.Blob] = true
	}
	if len(headBlobs) == 0 || len(all) <= len(headBlobs) {
		t.Fatalf("fixture shape: %d HEAD blobs, %d named objects", len(headBlobs), len(all))
	}

	facts := repo.Facts{PartialClone: true, PromisorRemotes: []string{"origin"}}
	reader := NewReader(t.Context(), target, ReaderOptions{Gate: GateRequired(&facts, false)})
	defer reader.Close()
	unavailable, present := 0, 0
	for _, oid := range all {
		blob, avail, err := reader.ReadBlob(t.Context(), oid)
		if err != nil {
			t.Fatalf("%s: %v", oid, err)
		}
		if missing[oid] != (avail == repo.BlobUnavailable) {
			t.Fatalf("%s: git says missing=%v, reader says %q", oid, missing[oid], avail)
		}
		switch avail {
		case repo.BlobUnavailable:
			unavailable++
			if blob.Data != nil || headBlobs[oid] {
				t.Fatalf("%s unavailable but %v / in HEAD %v", oid, blob.Data != nil, headBlobs[oid])
			}
		case repo.Present:
			present++
			if info, _, err := reader.Info(t.Context(), oid); err != nil || info.Size != blob.Size {
				t.Fatalf("%s: info %+v %v, blob size %d", oid, info, err, blob.Size)
			} else if info.Type == "blob" && gitBlobID(blob.Data, oid.String()) != oid.String() {
				t.Fatalf("%s: wrong content", oid) // trees are listed too; only blobs hash this way
			}
		default:
			t.Fatalf("availability %q", avail)
		}
	}
	for oid := range headBlobs {
		if _, avail, err := reader.ReadBlob(t.Context(), oid); err != nil || avail != repo.Present {
			t.Fatalf("HEAD blob %s: %v %v", oid, avail, err)
		}
	}
	if unavailable == 0 || present == 0 {
		t.Fatalf("expected both kinds: %d unavailable, %d present", unavailable, present)
	}
	info, avail, err := reader.Info(t.Context(), all[len(all)-1])
	if err != nil {
		t.Fatalf("info %+v %v %v", info, avail, err)
	}
	if data, err := os.ReadFile(log); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}

func TestGatedReaderSeesBlobCreatedAfterPresenceBuild(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	log := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	target := realTarget(t, clone)
	facts := repo.Facts{PartialClone: true, PromisorRemotes: []string{"origin"}}
	reader := NewReader(t.Context(), target, ReaderOptions{Gate: GateRequired(&facts, false)})
	defer reader.Close()
	if err := reader.RefreshPresence(t.Context()); err != nil {
		t.Fatal(err)
	}
	content := "created after the presence set was built\n"
	if err := os.WriteFile(filepath.Join(clone, "late-blob.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	oidText := strings.TrimSpace(testsupport.ScratchGit(t, clone, "hash-object", "-w", "late-blob.txt"))
	oid, err := core.ParseContentOID(oidText)
	if err != nil {
		t.Fatal(err)
	}
	blob, avail, err := reader.ReadBlob(t.Context(), oid)
	if err != nil || avail != repo.Present || string(blob.Data) != content {
		t.Fatalf("late blob: %q %v %v", blob.Data, avail, err)
	}
	if data, err := os.ReadFile(log); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}

func TestEarlyBreakEndsTheProcess(t *testing.T) {
	root := testsupport.Sandbox(t, "small", "telltale")
	dir := filepath.Join(root, "telltale")
	target := realTarget(t, dir)
	spy := &spyRunner{Runner: target.Runner}
	target.Runner = spy
	for _, err := range NewTreeLister(target, false).List(t.Context(), headCommit(t, dir)) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	for _, err := range NewIndexLister(target).List(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	for _, err := range NewStatusReader(target).Entries(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if spy.started.Load() != 3 || spy.finished.Load() != 3 {
		t.Fatalf("started %d, finished %d", spy.started.Load(), spy.finished.Load())
	}
}
