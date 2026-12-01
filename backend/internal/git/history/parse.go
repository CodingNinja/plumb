package history

import (
	"bytes"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/attribution"
)

// logFormat is the --format of every log pass: nine NUL-terminated header fields, the first prefixed by 0x01.
const logFormat = "--format=%x01%H%x00%P%x00%T%x00%an%x00%ae%x00%at%x00%ct%x00%s%x00%b%x00"

const headerFields = 9

// text decodes git output as UTF-8, replacing invalid bytes (names and messages may hold any bytes).
func text(b []byte) string { return strings.ToValidUTF8(string(b), "�") }

// rawMeta is one `--raw -z` meta record without its colon: `<srcmode> <dstmode> <srcoid> <dstoid> <status>[score]`.
type rawMeta struct {
	status       repo.ChangeStatus
	oldOID, blob string // "" for an all-zero oid
}

func (m rawMeta) takesTwoPaths() bool {
	return m.status == repo.Renamed || m.status == repo.Copied
}

func parseMeta(record []byte, command string) (rawMeta, error) {
	bad := func() error { return malformed(command, "raw meta: %q", clip(record)) }
	if len(record) == 0 || record[0] != ':' {
		return rawMeta{}, bad()
	}
	parts := bytes.Fields(record[1:])
	if len(parts) != 5 {
		return rawMeta{}, bad()
	}
	status := repo.ChangeStatus(parts[4][0])
	if !status.Valid() {
		return rawMeta{}, bad()
	}
	if score := parts[4][1:]; len(score) > 0 {
		if n, err := strconv.Atoi(string(score)); err != nil || n < 0 || n > 100 {
			return rawMeta{}, bad()
		}
	}
	zeroless := func(b []byte) string {
		if len(bytes.Trim(b, "0")) == 0 {
			return ""
		}
		return string(b)
	}
	return rawMeta{status: status, oldOID: zeroless(parts[2]), blob: zeroless(parts[3])}, nil
}

func clip(b []byte) []byte { return b[:min(len(b), 120)] }

func (m rawMeta) change(path, oldPath string) (repo.FileChange, error) {
	fc := repo.FileChange{Status: m.status}
	var err error
	if fc.Path, err = core.ParseRepoPath(path); err != nil {
		return fc, err
	}
	if oldPath != "" {
		if fc.OldPath, err = core.ParseRepoPath(oldPath); err != nil {
			return fc, err
		}
	}
	if m.blob != "" {
		if fc.Blob, err = core.ParseContentOID(m.blob); err != nil {
			return fc, err
		}
	}
	if m.oldOID != "" {
		if fc.OldBlob, err = core.ParseContentOID(m.oldOID); err != nil {
			return fc, err
		}
	}
	return fc, nil
}

type diffState int

const (
	expectEntry diffState = iota
	expectPath
	expectNewPath
	expectNumstatOld
	expectNumstatNew
)

type counts struct{ added, deleted *int }

// diffSection is the push parser for the `--raw` (and, in normal mode, `--numstat`) section after a commit header,
// or a whole `diff-tree` output. Feed it NUL-separated records, then call finished.
type diffSection struct {
	command string
	state   diffState
	meta    rawMeta
	oldPath string
	pending counts
	files   []repo.FileChange
	lines   map[string]counts
}

func newDiffSection(command string) *diffSection {
	return &diffSection{command: command}
}

// atBoundary reports whether the next record starts a new entry (so a commit header may legally come next).
func (d *diffSection) atBoundary() bool { return d.state == expectEntry }

func (d *diffSection) push(record []byte) error {
	switch d.state {
	case expectEntry:
		// git puts one newline between the formatted header and the first diff line.
		record = bytes.TrimPrefix(record, []byte{'\n'})
		if len(record) > 0 && record[0] == ':' {
			meta, err := parseMeta(record, d.command)
			if err != nil {
				return err
			}
			d.meta, d.state = meta, expectPath
			return nil
		}
		return d.pushNumstatHead(record)
	case expectPath:
		if d.meta.takesTwoPaths() {
			d.oldPath, d.state = string(record), expectNewPath
			return nil
		}
		return d.addChange(string(record), "")
	case expectNewPath:
		return d.addChange(string(record), d.oldPath)
	case expectNumstatOld:
		d.state = expectNumstatNew // the old path: the counts are keyed by the new one
	case expectNumstatNew:
		d.setLines(string(record), d.pending)
		d.state = expectEntry
	}
	return nil
}

func (d *diffSection) addChange(path, oldPath string) error {
	fc, err := d.meta.change(path, oldPath)
	if err != nil {
		return malformed(d.command, "%v", err)
	}
	d.files = append(d.files, fc)
	d.state = expectEntry
	return nil
}

func (d *diffSection) setLines(path string, c counts) {
	if d.lines == nil {
		d.lines = map[string]counts{}
	}
	d.lines[path] = c
}

// pushNumstatHead reads `<added> TAB <deleted> TAB <path>` (the path is empty for renames: the two paths follow).
func (d *diffSection) pushNumstatHead(record []byte) error {
	fields := bytes.SplitN(record, []byte{'\t'}, 3)
	bad := func() error { return malformed(d.command, "numstat: %q", clip(record)) }
	if len(fields) != 3 {
		return bad()
	}
	count := func(f []byte) (*int, error) {
		if string(f) == "-" {
			return nil, nil
		}
		n, err := strconv.Atoi(string(f))
		if err != nil || n < 0 {
			return nil, bad()
		}
		return &n, nil
	}
	added, err := count(fields[0])
	if err != nil {
		return err
	}
	deleted, err := count(fields[1])
	if err != nil {
		return err
	}
	c := counts{added, deleted}
	if len(fields[2]) == 0 {
		d.pending, d.state = c, expectNumstatOld
		return nil
	}
	d.setLines(string(fields[2]), c)
	return nil
}

// finished returns the files with their numstat counts merged in (matched by the new path); it fails when the
// output was cut inside an entry.
func (d *diffSection) finished() ([]repo.FileChange, error) {
	if !d.atBoundary() {
		return nil, malformed(d.command, "output ended inside an entry")
	}
	for i := range d.files {
		if c, ok := d.lines[d.files[i].Path.String()]; ok {
			d.files[i].LinesAdded, d.files[i].LinesDeleted = c.added, c.deleted
		}
	}
	return d.files, nil
}

type logState int

const (
	logIdle logState = iota
	logHeader
	logSeparator
	logDiff
)

// logParser is the push parser for `git log -z --raw [--numstat] <logFormat>`. Per commit: nine NUL-terminated
// header fields, one empty record that -z adds, then the diff section. A record starting with 0x01 where an entry
// could begin is the next commit.
type logParser struct {
	state   logState
	fields  [][]byte
	section *diffSection
}

// push returns the commit this record completed, if any (a commit is complete when the next one starts).
func (p *logParser) push(record []byte) (*Entry, error) {
	switch p.state {
	case logIdle:
		return nil, p.begin(record)
	case logHeader:
		p.fields = append(p.fields, record)
		if len(p.fields) == headerFields {
			p.state = logSeparator
		}
		return nil, nil
	case logSeparator:
		if len(record) != 0 {
			return nil, malformed("log", "expected the empty separator after the header")
		}
		p.section, p.state = newDiffSection("log"), logDiff
		return nil, nil
	default:
		if p.section.atBoundary() && len(record) > 0 && record[0] == 0x01 {
			done, err := p.assemble()
			if err != nil {
				return nil, err
			}
			return done, p.begin(record)
		}
		return nil, p.section.push(record)
	}
}

// finish returns the last commit once the stream has ended.
func (p *logParser) finish() (*Entry, error) {
	switch p.state {
	case logIdle:
		return nil, nil
	case logDiff:
		e, err := p.assemble()
		p.state = logIdle
		return e, err
	default:
		return nil, malformed("log", "output ended inside a commit header")
	}
}

func (p *logParser) begin(record []byte) error {
	if len(record) == 0 || record[0] != 0x01 {
		return malformed("log", "expected a commit header: %q", clip(record))
	}
	p.fields = append(p.fields[:0], record[1:])
	p.state = logHeader
	return nil
}

func (p *logParser) assemble() (*Entry, error) {
	f := p.fields
	oid := string(f[0])
	bad := func(what string, err error) error { return malformed("log", "%s of %s: %v", what, oid, err) }
	authorTime, err := strconv.ParseInt(string(f[5]), 10, 64)
	if err != nil {
		return nil, bad("author time", err)
	}
	committerTime, err := strconv.ParseInt(string(f[6]), 10, 64)
	if err != nil {
		return nil, bad("committer time", err)
	}
	c := repo.Commit{
		AuthorName:  text(f[3]),
		AuthorEmail: text(f[4]),
		AuthoredAt:  time.Unix(authorTime, 0).UTC(),
		CommittedAt: time.Unix(committerTime, 0).UTC(),
		Subject:     text(f[7]),
	}
	if c.OID, err = core.ParseObjectID(oid); err != nil {
		return nil, bad("oid", err)
	}
	if c.Tree, err = core.ParseObjectID(string(f[2])); err != nil {
		return nil, bad("tree", err)
	}
	for parent := range strings.FieldsSeq(string(f[1])) {
		id, err := core.ParseObjectID(parent)
		if err != nil {
			return nil, bad("parent", err)
		}
		c.Parents = append(c.Parents, id)
	}
	rawBody := text(f[8])
	c.Body = trimRightSpace(rawBody)
	c.Trailers = parseTrailers(c.Body)
	kind, rule := attribution.Attribute(&attribution.Meta{
		Trailers:    c.Trailers,
		Body:        c.Subject + "\n\n" + rawBody,
		AuthorName:  c.AuthorName,
		AuthorEmail: c.AuthorEmail,
	})
	c.AgentKind, c.AgentRule = kind.String(), rule
	files, err := p.section.finished()
	if err != nil {
		return nil, err
	}
	p.state, p.section = logIdle, nil
	return &Entry{Commit: c, Files: files}, nil
}
