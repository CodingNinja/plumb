package objects

import (
	"bytes"
	"context"
	"errors"
	"io"
	"iter"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// fakeCatFile is a Runner whose sessions speak the cat-file --batch-command protocol over an in-memory store.
type fakeCatFile struct {
	mu      sync.Mutex
	store   map[string][]byte // oid → content; absent → missing
	opened  int
	live    int
	maxLive int
	sent    []string // every command line, in order, across sessions
	hang    bool     // never answer (for cancellation)
	records map[string][]string
}

func (f *fakeCatFile) Run(context.Context, contract.Invocation) (contract.Output, error) {
	return contract.Output{}, errors.New("not used")
}

func (f *fakeCatFile) Records(_ context.Context, inv contract.Invocation, _ byte) iter.Seq2[[]byte, error] { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	return func(yield func([]byte, error) bool) {
		for _, r := range f.records[strings.Join(inv.Args, " ")] {
			if !yield([]byte(r), nil) {
				return
			}
		}
	}
}

func (f *fakeCatFile) OpenSession(ctx context.Context, inv contract.Invocation) (contract.Session, error) { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	if strings.Join(inv.Args, " ") != "cat-file --batch-command --buffer" {
		return nil, errors.New("unexpected session args")
	}
	f.mu.Lock()
	f.opened++
	f.live++
	f.maxLive = max(f.maxLive, f.live)
	f.mu.Unlock()
	s := &fakeSession{f: f, out: make(chan []byte, 1024), done: make(chan struct{})}
	context.AfterFunc(ctx, func() { _ = s.Close() })
	return s, nil
}

type fakeSession struct {
	f       *fakeCatFile
	pending [][]byte
	out     chan []byte
	done    chan struct{}
	once    sync.Once
	partial bool // deliver replies in 3-byte chunks
	rest    []byte
}

func (s *fakeSession) Send(p []byte) error {
	for line := range strings.SplitSeq(strings.TrimRight(string(p), "\n"), "\n") {
		s.f.mu.Lock()
		s.f.sent = append(s.f.sent, line)
		hang := s.f.hang
		s.f.mu.Unlock()
		if hang {
			continue
		}
		if line == "flush" {
			for _, r := range s.pending {
				s.out <- r
			}
			s.pending = nil
			continue
		}
		verb, oid, _ := strings.Cut(line, " ")
		data, ok := s.f.store[oid]
		var reply []byte
		switch {
		case !ok:
			reply = []byte(oid + " missing\n")
		case verb == "contents":
			reply = append([]byte(oid+" blob "+itoa(len(data))+"\n"), data...)
			reply = append(reply, '\n')
		default:
			reply = []byte(oid + " blob " + itoa(len(data)) + "\n")
		}
		s.pending = append(s.pending, reply)
	}
	return nil
}

func itoa(n int) string { return strings.TrimSpace(strings.Repeat(" ", 0) + string(appendInt(nil, n))) }

func appendInt(b []byte, n int) []byte {
	if n == 0 {
		return append(b, '0')
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return append(b, d...)
}

func (s *fakeSession) Records() iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		if len(s.rest) == 0 {
			select {
			case s.rest = <-s.out:
			case <-s.done:
				return
			}
		}
		n := len(s.rest)
		if s.partial {
			n = min(3, n)
		}
		chunk := bytes.Clone(s.rest[:n])
		s.rest = s.rest[n:]
		yield(chunk, nil)
	}
}

func (s *fakeSession) Close() error {
	s.once.Do(func() {
		close(s.done)
		s.f.mu.Lock()
		s.f.live--
		s.f.mu.Unlock()
	})
	return nil
}

func oidOf(c byte) core.ContentOID {
	oid, err := core.ParseContentOID(strings.Repeat(string(c), 40))
	if err != nil {
		panic(err)
	}
	return oid
}

func TestReaderProtocolAndFlush(t *testing.T) {
	f := &fakeCatFile{store: map[string][]byte{}}
	var oids []core.ContentOID
	for i := range 150 {
		oid, _ := core.ParseContentOID(strings.Repeat("a", 36) + strings.Repeat(string(rune('0'+i/100)), 1) + string(rune('0'+i/10%10)) + string(rune('0'+i%10)) + "b")
		oids = append(oids, oid)
		switch i % 3 {
		case 0:
			f.store[oid.String()] = []byte("line one\n\nline three\n\x00 binary \n")
		case 1:
			f.store[oid.String()] = nil // the empty blob
		}
	}
	r := NewReader(t.Context(), Target{Runner: f, Worktree: "/w"}, ReaderOptions{})
	defer r.Close()
	got, err := r.ReadBlobs(t.Context(), oids)
	if err != nil {
		t.Fatal(err)
	}
	for i, res := range got {
		switch i % 3 {
		case 0:
			if res.Availability != repo.Present || string(res.Blob.Data) != "line one\n\nline three\n\x00 binary \n" || res.Blob.Size != int64(len(res.Blob.Data)) || res.Blob.OID != oids[i] {
				t.Fatalf("%d: %+v", i, res)
			}
		case 1:
			if res.Availability != repo.Present || len(res.Blob.Data) != 0 || res.Blob.Size != 0 {
				t.Fatalf("%d empty: %+v", i, res)
			}
		default:
			if res.Availability != repo.BlobUnavailable || res.Blob.Data != nil {
				t.Fatalf("%d missing: %+v", i, res)
			}
		}
	}
	// 150 commands: flush after 64, 64 and 22; one session served them.
	flushes, commands := 0, 0
	for i, line := range f.sent {
		switch {
		case line == "flush":
			flushes++
			if i > 0 && f.sent[i-1] == "flush" {
				t.Fatal("empty flush")
			}
		case strings.HasPrefix(line, "contents "):
			commands++
		default:
			t.Fatalf("unexpected command %q", line)
		}
	}
	if flushes != 3 || commands != 150 || f.opened != 1 {
		t.Fatalf("flushes %d commands %d sessions %d", flushes, commands, f.opened)
	}
	infos, err := r.InfoMany(t.Context(), oids[:3])
	if err != nil || infos[0].Info.Size != int64(len(f.store[oids[0].String()])) || infos[1].Info.Type != "blob" || infos[2].Availability != repo.BlobUnavailable {
		t.Fatalf("%+v %v", infos, err)
	}
	if f.opened != 1 {
		t.Fatal("the idle session was not reused")
	}
}

func TestReaderChunkedReplies(t *testing.T) {
	f := &fakeCatFile{store: map[string][]byte{oidOf('c').String(): []byte("x\ny\n")}}
	r := NewReader(t.Context(), Target{Runner: &chunky{f}, Worktree: "/w"}, ReaderOptions{})
	defer r.Close()
	blob, avail, err := r.ReadBlob(t.Context(), oidOf('c'))
	if err != nil || avail != repo.Present || string(blob.Data) != "x\ny\n" {
		t.Fatalf("%+v %v %v", blob, avail, err)
	}
}

// chunky makes every session deliver 3-byte chunks.
type chunky struct{ *fakeCatFile }

func (c *chunky) OpenSession(ctx context.Context, inv contract.Invocation) (contract.Session, error) { //nolint:gocritic // hugeParam: contract.Runner takes Invocation by value.
	s, err := c.fakeCatFile.OpenSession(ctx, inv)
	if err == nil {
		s.(*fakeSession).partial = true
	}
	return s, err
}

func TestReaderAtMostTwoSessions(t *testing.T) {
	f := &fakeCatFile{store: map[string][]byte{oidOf('d').String(): []byte("d")}}
	r := NewReader(t.Context(), Target{Runner: f, Worktree: "/w"}, ReaderOptions{})
	defer r.Close()
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, avail, err := r.ReadBlob(t.Context(), oidOf('d')); err != nil || avail != repo.Present {
				t.Errorf("%v %v", avail, err)
			}
		})
	}
	wg.Wait()
	if f.maxLive > 2 || f.opened > 2 {
		t.Fatalf("max live %d, opened %d", f.maxLive, f.opened)
	}
}

func TestReaderGateNeverAsksForAbsentIDs(t *testing.T) {
	present, absent := oidOf('1'), oidOf('2')
	f := &fakeCatFile{
		store: map[string][]byte{present.String(): []byte("p"), absent.String(): []byte("must never be read")},
		records: map[string][]string{
			"cat-file --batch-check=%(objectname) --batch-all-objects --unordered": {present.String(), strings.Repeat("3", 40)},
		},
	}
	r := NewReader(t.Context(), Target{Runner: f, Worktree: "/w"}, ReaderOptions{Gate: true})
	defer r.Close()
	res, err := r.ReadBlobs(t.Context(), []core.ContentOID{absent, present, absent})
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Availability != repo.BlobUnavailable || res[2].Availability != repo.BlobUnavailable || res[1].Availability != repo.Present {
		t.Fatalf("%+v", res)
	}
	if _, avail, err := r.Info(t.Context(), absent); err != nil || avail != repo.BlobUnavailable {
		t.Fatalf("%v %v", avail, err)
	}
	for _, line := range f.sent {
		if strings.Contains(line, absent.String()) {
			t.Fatalf("an absent id reached cat-file: %q", line)
		}
	}
	// Only absent ids: no session is needed at all.
	before := f.opened
	if _, err := r.ReadBlobs(t.Context(), []core.ContentOID{absent}); err != nil || f.opened != before {
		t.Fatalf("opened a session for nothing: %v", err)
	}
}

func TestGateRequired(t *testing.T) {
	cases := []struct {
		facts repo.Facts
		guard bool
		want  bool
	}{
		{repo.Facts{}, false, false},
		{repo.Facts{}, true, false},
		{repo.Facts{PartialClone: true}, false, true},
		{repo.Facts{PromisorRemotes: []string{"origin"}}, false, false},
		{repo.Facts{PromisorRemotes: []string{"origin"}}, true, true},
	}
	for _, c := range cases {
		if got := GateRequired(&c.facts, c.guard); got != c.want {
			t.Errorf("%+v guard=%v: %v", c.facts, c.guard, got)
		}
	}
}

func TestReaderCancelAndClose(t *testing.T) {
	f := &fakeCatFile{store: map[string][]byte{oidOf('e').String(): []byte("e")}, hang: true}
	r := NewReader(t.Context(), Target{Runner: f, Worktree: "/w"}, ReaderOptions{})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := r.ReadBlob(ctx, oidOf('e')); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got %v", err)
	}
	f.mu.Lock()
	f.hang = false
	f.mu.Unlock()
	// The broken session was dropped; a new one answers.
	if blob, avail, err := r.ReadBlob(t.Context(), oidOf('e')); err != nil || avail != repo.Present || string(blob.Data) != "e" {
		t.Fatalf("%v %v", avail, err)
	}
	if f.opened != 2 {
		t.Fatalf("opened %d", f.opened)
	}
	r.Close()
	r.Close()
	if f.live != 0 {
		t.Fatalf("%d sessions still live", f.live)
	}
	if _, _, err := r.ReadBlob(t.Context(), oidOf('e')); !errors.Is(err, ErrClosed) {
		t.Fatalf("want ErrClosed, got %v", err)
	}
}

func TestReaderRejectsWrongReply(t *testing.T) {
	r := NewReader(t.Context(), Target{Runner: &liar{}, Worktree: "/w"}, ReaderOptions{})
	defer r.Close()
	if _, _, err := r.ReadBlob(t.Context(), oidOf('f')); !errors.Is(err, errMalformed) {
		t.Fatalf("want malformed, got %v", err)
	}
}

type liar struct{ fakeCatFile }

func (l *liar) OpenSession(context.Context, contract.Invocation) (contract.Session, error) {
	return &liarSession{}, nil
}

type liarSession struct{ sent bool }

func (s *liarSession) Send([]byte) error { s.sent = true; return nil }
func (s *liarSession) Records() iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		yield([]byte(strings.Repeat("9", 40)+" blob 1\nx\n"), nil)
	}
}
func (s *liarSession) Close() error { return nil }

func TestReaderSessionEnds(t *testing.T) {
	r := NewReader(t.Context(), Target{Runner: &dying{}, Worktree: "/w"}, ReaderOptions{})
	defer r.Close()
	if _, _, err := r.ReadBlob(t.Context(), oidOf('f')); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("want unexpected EOF, got %v", err)
	}
}

type dying struct{ fakeCatFile }

func (d *dying) OpenSession(context.Context, contract.Invocation) (contract.Session, error) {
	return &dyingSession{}, nil
}

type dyingSession struct{}

func (*dyingSession) Send([]byte) error { return nil }
func (*dyingSession) Records() iter.Seq2[[]byte, error] {
	return func(func([]byte, error) bool) {}
}
func (*dyingSession) Close() error { return nil }

func TestParseTreeRecord(t *testing.T) {
	sha1 := strings.Repeat("a", 40)
	sha256 := strings.Repeat("b", 64)
	commit := strings.Repeat("c", 40)
	cases := []struct {
		in      string
		path    string
		mode    repo.Mode
		size    int64
		gitlink bool
		bad     bool
	}{
		{"100644 blob " + sha1 + "      12\tdocs/a b.md", "docs/a b.md", repo.ModeFile, 12, false, false},
		{"100755 blob " + sha256 + "       0\trun.sh", "run.sh", repo.ModeExecutable, 0, false, false},
		{"120000 blob " + sha1 + "       5\tlink", "link", repo.ModeSymlink, 5, false, false},
		{"160000 commit " + commit + "       -\tsub", "sub", repo.ModeGitlink, -1, true, false},
		{"100644 blob " + sha1 + "\tno-size.md", "no-size.md", repo.ModeFile, -1, false, false},
		{"100644 blob " + sha1 + " 1\ttab\tin name.md", "tab\tin name.md", repo.ModeFile, 1, false, false},
		{"100644 blob " + sha1 + "    12", "", 0, 0, false, true},
		{"100644 blob xyz\tp", "", 0, 0, false, true},
		{"100644 tree " + sha1 + "\tp", "", 0, 0, false, true},
		{"10x644 blob " + sha1 + "\tp", "", 0, 0, false, true},
		{"100644 blob " + sha1 + "      1x\tp", "", 0, 0, false, true},
	}
	for _, c := range cases {
		e, err := parseTreeRecord([]byte(c.in))
		if c.bad {
			if !errors.Is(err, errMalformed) {
				t.Errorf("%q: want malformed, got %v", c.in, err)
			}
			continue
		}
		if err != nil || e.Path.String() != c.path || e.Mode != c.mode || e.Size != c.size || e.Gitlink.IsZero() == c.gitlink || e.Blob.IsZero() == !c.gitlink {
			t.Errorf("%q: %+v %v", c.in, e, err)
		}
	}
}

func TestParseIndexRecord(t *testing.T) {
	sha1 := strings.Repeat("a", 40)
	sha256 := strings.Repeat("b", 64)
	cases := []struct {
		in        string
		path      string
		untracked bool
		stage     int
		mode      repo.Mode
	}{
		{"100644 " + sha1 + " 0\tdocs/a.md", "docs/a.md", false, 0, repo.ModeFile},
		{"100755 " + sha256 + " 2\tx y.sh", "x y.sh", false, 2, repo.ModeExecutable},
		{"160000 " + sha1 + " 0\tsub", "sub", false, 0, repo.ModeGitlink},
		{"notes/new.md", "notes/new.md", true, 0, 0},
		{"100644 " + sha1 + " 9\tnot-staged", "", false, 0, 0}, // stage 9 is not a stage: the whole record is a path
		{"100644 " + sha1 + " 0", "100644 " + sha1 + " 0", true, 0, 0},
	}
	for _, c := range cases {
		e, err := parseIndexRecord([]byte(c.in))
		if c.path == "" {
			if err == nil && !e.Untracked {
				t.Errorf("%q parsed as staged: %+v", c.in, e)
			}
			continue
		}
		if err != nil || e.Path.String() != c.path || e.Untracked != c.untracked || e.Stage != c.stage || e.Mode != c.mode {
			t.Errorf("%q: %+v %v", c.in, e, err)
		}
	}
	if e, _ := parseIndexRecord([]byte("160000 " + sha1 + " 0\tsub")); e.Gitlink.IsZero() || !e.Blob.IsZero() {
		t.Errorf("gitlink: %+v", e)
	}
}

func TestParseStatusRecords(t *testing.T) {
	h := strings.Repeat("a", 40)
	i := strings.Repeat("b", 40)
	zero := strings.Repeat("0", 40)
	e, keep, err := parseStatusRecord([]byte("1 MM N... 100644 100644 100755 " + h + " " + i + " my docs/a b.md"))
	if err != nil || !keep || e.Kind != repo.StatusTracked || e.Staged != repo.Modified || e.Unstaged != repo.Modified ||
		e.Path.String() != "my docs/a b.md" || e.FileMode != repo.ModeExecutable || e.HeadBlob.String() != h || e.IndexBlob.String() != i {
		t.Fatalf("%+v %v", e, err)
	}
	e, _, err = parseStatusRecord([]byte("1 A. N... 000000 100644 100644 " + zero + " " + i + " n.md"))
	if err != nil || e.Staged != repo.Added || e.Unstaged != 0 || !e.HeadBlob.IsZero() || e.HeadMode != 0 {
		t.Fatalf("%+v %v", e, err)
	}
	e, _, err = parseStatusRecord([]byte("1 .D N... 100644 100644 000000 " + h + " " + h + " gone.md"))
	if err != nil || e.Unstaged != repo.Deleted || e.FileMode != 0 {
		t.Fatalf("%+v %v", e, err)
	}
	e, keep, err = parseStatusRecord([]byte("u UU N... 100644 100644 100644 100644 " + h + " " + i + " " + zero + " c.md"))
	if err != nil || !keep || e.Kind != repo.StatusUnmerged || e.Path.String() != "c.md" {
		t.Fatalf("%+v %v", e, err)
	}
	e, _, err = parseStatusRecord([]byte("? new dir/x.md"))
	if err != nil || e.Kind != repo.StatusUntracked || e.Path.String() != "new dir/x.md" {
		t.Fatalf("%+v %v", e, err)
	}
	e, _, err = parseStatusRecord([]byte("? nested/"))
	if err != nil || e.Path.String() != "nested" {
		t.Fatalf("%+v %v", e, err)
	}
	if _, keep, err = parseStatusRecord([]byte("! build/out.o")); err != nil || keep {
		t.Fatalf("ignored record kept=%v err=%v", keep, err)
	}
	for _, bad := range []string{"", "1", "2 R. N... 1 1 1 a b R1 x", "1 M. N... 100644 100644 100644 " + h + " " + i, "1 X. N... 100644 100644 100644 " + h + " " + i + " p", "? "} {
		if _, _, err := parseStatusRecord([]byte(bad)); !errors.Is(err, errMalformed) {
			t.Errorf("%q: want malformed, got %v", bad, err)
		}
	}
}

func TestParseHeader(t *testing.T) {
	var h StatusHeader
	oid := strings.Repeat("d", 40)
	for _, line := range []string{"branch.oid " + oid, "branch.head main", "branch.upstream origin/main", "branch.ab +3 -1", "stash 2"} {
		if err := parseHeaderLine(&h, []byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if h.OID.String() != oid || h.Head != "main" || h.Upstream != "origin/main" || !h.HasAhead || h.Ahead != 3 || h.Behind != 1 || h.Detached {
		t.Fatalf("%+v", h)
	}
	h = StatusHeader{}
	_ = parseHeaderLine(&h, []byte("branch.oid (initial)"))
	_ = parseHeaderLine(&h, []byte("branch.head (detached)"))
	if !h.OID.IsZero() || !h.Detached || h.Head != "" {
		t.Fatalf("%+v", h)
	}
	if err := parseHeaderLine(&h, []byte("branch.ab 3 1")); !errors.Is(err, errMalformed) {
		t.Fatalf("%v", err)
	}
}
