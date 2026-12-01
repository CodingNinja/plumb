package content

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// PreviewAdapter is the adapter id of a provisional content row (Preview). No adapter has it, so the content pass
// finds the row stale and extracts the content again: the full extraction replaces the row in place.
const PreviewAdapter = "provisional"

// PreviewBytes is how much of each knowledge file a preview reads for its title (§16: titles from the first 4 KB).
const PreviewBytes = 4 << 10

// previewBatch is the number of files one preview batch reads and writes.
const previewBatch = 100

// Preview is one knowledge file of a snapshot as the first 4 KB show it: enough for a list row (the title), nothing
// the full extraction owns.
type Preview struct {
	Path    core.RepoPath
	Content core.ContentOID
	Title   string
	// TitleSource is frontmatter, h1, setext or filename: the full extraction's own vocabulary.
	TitleSource string
}

// Preview streams the knowledge files of the snapshot that hold a committed blob, in batches: it reads the first
// PreviewBytes of each blob, takes the title the full extraction would take from them (front matter title, first
// level-1 heading, else the file name), stores a provisional content row for each blob the index holds no content
// for yet, and hands the batch to onBatch. It never overwrites a stored content, whatever its adapter.
//
// A provisional row has the adapter PreviewAdapter and a byte size of 0: the content pass extracts it again, and the
// exact-search projection (which only projects a content whose size matches the blob) leaves it alone until then, so
// nothing is ever indexed from a truncated read. History is never read: the cost is the number of knowledge files.
func (p *Pass) Preview(ctx context.Context, key store.SnapshotKey, onBatch func(context.Context, []Preview) error) (int, error) {
	var (
		batch []store.SnapshotFile
		total int
	)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := p.previewBatch(ctx, batch, onBatch)
		batch = batch[:0]
		total += n
		return err
	}
	for f, err := range p.d.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return total, fmt.Errorf("content: files of %s: %w", key.ViewID(), err)
		}
		switch {
		case f.Kind != store.FileKnowledge || f.Status != store.FileClean || f.Content.IsZero() || f.IgnoredUntracked,
			f.Availability != "" && f.Availability != repo.Present:
			continue // a worktree file or a file with no committed blob gets its row from the full extraction
		}
		batch = append(batch, f)
		if len(batch) >= previewBatch {
			if err := flush(); err != nil {
				return total, err
			}
		}
	}
	return total, flush()
}

// previewBatch previews up to previewBatch files.
func (p *Pass) previewBatch(ctx context.Context, files []store.SnapshotFile, onBatch func(context.Context, []Preview) error) (int, error) {
	type read struct {
		head []byte
		ok   bool
	}
	reads, err := runPool(ctx, p.workers, files, func(ctx context.Context, _ int, f store.SnapshotFile) read {
		// The files the full extraction gives a content row, no others: a row for a file no adapter reads would
		// stay provisional for good.
		if f.Size != nil && *f.Size > HugeBytes {
			_, ok := p.d.Selector.Select(f.Path, nil)
			return read{ok: ok} // never read; the file name is its title
		}
		b, avail, err := p.d.Source.ReadBlob(ctx, f.Content)
		if err != nil || avail != repo.Present || len(b.Data) > HugeBytes {
			return read{}
		}
		if _, ok := p.d.Selector.Select(f.Path, contract.SniffOf(b.Data)); !ok {
			return read{}
		}
		return read{head: b.Data[:min(len(b.Data), PreviewBytes)], ok: true}
	})
	if err != nil {
		return 0, err
	}
	var out []Preview
	var oids []core.ContentOID
	for i := range files {
		if !reads[i].ok {
			continue // unreadable now: the full extraction decides what it is
		}
		title, src := PreviewTitle(reads[i].head, files[i].Path.String())
		out = append(out, Preview{Path: files[i].Path, Content: files[i].Content, Title: title, TitleSource: src})
		oids = append(oids, files[i].Content)
	}
	if len(out) == 0 {
		return 0, nil
	}
	have, err := p.d.Content.Signals(ctx, oids)
	if err != nil {
		return 0, fmt.Errorf("content: stored contents: %w", err)
	}
	var recs []*store.ContentRecord
	seen := map[core.ContentOID]bool{}
	now := p.d.Clock.Now().UTC()
	for i := range out {
		oid := out[i].Content
		if _, ok := have[oid]; ok || seen[oid] {
			continue
		}
		seen[oid] = true
		recs = append(recs, &store.ContentRecord{
			OID: oid, AdapterID: PreviewAdapter, AdapterVersion: 1, Title: out[i].Title, TitleSource: out[i].TitleSource,
			NormalizedSHA256: sum([]byte(oid.String())), ParsedAt: now,
		})
	}
	if len(recs) > 0 {
		err = p.d.Content.Update(ctx, func(tx store.ContentTx) error {
			for _, r := range recs {
				if err := tx.PutContent(r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return 0, fmt.Errorf("content: write previews: %w", err)
		}
	}
	if onBatch != nil {
		if err := onBatch(ctx, out); err != nil {
			return len(out), err
		}
	}
	return len(out), nil
}

// PreviewTitle is the title of a document from the head of its bytes: the front matter's title, else the first
// level-1 heading (ATX, or setext with a === underline) outside a code fence, else the file's base name without its
// extension. It is the rule of the full extraction (markdown/parse) applied to the head.
func PreviewTitle(head []byte, docPath string) (title, source string) {
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	lines := strings.Split(strings.ReplaceAll(string(head), "\r\n", "\n"), "\n")
	i := 0
	if len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---" {
		for j := 1; j < len(lines); j++ {
			l := strings.TrimRight(lines[j], " \t")
			if l == "---" || l == "..." {
				i = j + 1
				break
			}
			if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "title" {
				if t := unquote(strings.TrimSpace(v)); t != "" {
					return t, "frontmatter"
				}
			}
		}
	}
	fence := ""
	for ; i < len(lines); i++ {
		l := lines[i]
		trimmed := strings.TrimLeft(l, " ")
		if len(l)-len(trimmed) > 3 {
			continue // indented code
		}
		if f := fenceOf(trimmed); f != "" {
			switch {
			case fence == "":
				fence = f
			case strings.HasPrefix(f, fence[:1]) && len(f) >= len(fence):
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "# "); ok || trimmed == "#" {
			if t := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest), "#")); t != "" {
				return t, "h1"
			}
			continue
		}
		if i+1 < len(lines) && strings.TrimSpace(trimmed) != "" && isSetextH1(lines[i+1]) {
			return strings.TrimSpace(trimmed), "setext"
		}
	}
	base := path.Base(docPath)
	if name := strings.TrimSuffix(base, path.Ext(base)); name != "" {
		return name, "filename"
	}
	return base, "filename"
}

func fenceOf(s string) string {
	for _, c := range []string{"```", "~~~"} {
		if strings.HasPrefix(s, c) {
			return s[:len(s)-len(strings.TrimLeft(s, c[:1]))]
		}
	}
	return ""
}

func isSetextH1(l string) bool {
	l = strings.TrimSpace(l)
	return len(l) > 0 && strings.Trim(l, "=") == ""
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
