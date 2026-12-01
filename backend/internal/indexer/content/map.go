package content

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

// stamp is what the pass, not the adapter, owns in a contents row.
type stamp struct {
	adapter  contract.ID
	version  int
	parseMS  float64
	parsedAt time.Time
	// language is the file's classified language, the fallback language of a synthesized source parse.
	language string
}

// record maps an adapter's Output to the store records of one content. It fails when the output holds a value the
// store would reject, so that the caller can fall back to a source_only row instead of failing the pass.
func record(oid core.ContentOID, data []byte, out *contract.Output, st stamp) (*store.ContentRecord, error) {
	c := &out.Content
	if err := validate(out); err != nil {
		return nil, err
	}
	rec := &store.ContentRecord{
		OID: oid, AdapterID: string(st.adapter), AdapterVersion: st.version,
		ByteSize: c.ByteSize, LineCount: c.LineCount, WordCount: c.WordCount,
		Title: c.Title, TitleSource: string(c.TitleSource), FirstParagraph: c.FirstParagraph,
		FrontmatterError: c.FrontmatterError, NormalizedSHA256: c.NormalizedSHA256,
		MinHash: slices.Clone(c.MinHash), SimHash: c.SimHash,
		TasksTotal: c.TasksTotal, TasksChecked: c.TasksChecked, HasMermaid: c.HasMermaid, HasMath: c.HasMath,
		HedgeDensity: c.HedgeDensity, SourceEncoding: string(c.Encoding), LineEndings: string(c.LineEndings),
		Language: c.Language, GeneratedReason: string(c.Generated), IsLFSPointer: c.IsLFSPointer,
		ParseStatus: string(c.ParseStatus), ParseMS: st.parseMS, ParsedAt: st.parsedAt,
	}
	if rec.NormalizedSHA256 == "" {
		rec.NormalizedSHA256 = sum(data)
	}
	if c.Frontmatter != nil {
		b, err := json.Marshal(c.Frontmatter, json.Deterministic(true))
		if err != nil {
			return nil, fmt.Errorf("frontmatter: %w", err)
		}
		rec.Frontmatter = string(b)
	}
	for _, f := range c.StructureFeatures {
		rec.StructureFeatures = append(rec.StructureFeatures, store.ContentFeature{Name: f.Name, Value: f.Value})
	}
	for i := range out.Sections {
		s := &out.Sections[i]
		rec.Sections = append(rec.Sections, store.SectionRecord{
			Ordinal: s.Ordinal, ParentOrdinal: s.Parent, Level: s.Level, Heading: s.Heading, Anchor: s.Anchor,
			Path: s.Path, StartLine: s.Range.StartLine, EndLine: s.Range.EndLine,
			StartByte: s.Range.StartByte, EndByte: s.Range.EndByte, WordCount: s.WordCount,
			BodySHA256: s.BodySHA256, SimHash: s.SimHash,
		})
	}
	for i := range out.Links {
		l := &out.Links[i]
		// The ordinal is the position in the adapter's output order (LinkKey).
		rec.Links = append(rec.Links, store.LinkRecord{
			Key: store.LinkKey{ContentOID: oid, Ordinal: i}, SectionOrdinal: l.SectionOrdinal, Kind: string(l.Kind),
			Raw: l.Raw, TargetPath: asWritten(l), TargetAnchor: l.TargetAnchor, IsExternal: l.IsExternal,
			ContextSupersedes: l.ContextSupersedes, Line: l.Range.StartLine, Col: l.Range.Col,
			StartByte: l.Range.StartByte, EndByte: l.Range.EndByte,
		})
	}
	for i := range out.Symbols {
		s := &out.Symbols[i]
		rec.Symbols = append(rec.Symbols, store.SymbolRecord{
			ContentOID: oid, Name: s.Name, QualifiedName: s.QualifiedName, Kind: string(s.Kind),
			Container: s.Container, StartLine: s.Range.StartLine, EndLine: s.Range.EndLine,
			Signature: s.Signature, SignatureHash: s.SignatureHash, BodyHash: s.BodyHash, DocComment: s.DocComment,
			Exported: s.Exported,
		})
	}
	switch sp := out.SourceParse; {
	case sp != nil:
		rec.SourceParse = &store.SourceParseRecord{
			Language: string(sp.Language), Extractor: sp.Extractor, SymbolCount: sp.SymbolCount,
			ParseMS: st.parseMS, ParsedAt: st.parsedAt,
		}
	case len(rec.Symbols) > 0:
		// A non-source adapter's symbols (endpoints, config keys, scripts) hang off a source parse of its own.
		rec.SourceParse = &store.SourceParseRecord{
			Language: st.language, Extractor: fmt.Sprintf("%s@%d", st.adapter, st.version),
			SymbolCount: len(rec.Symbols), ParseMS: st.parseMS, ParsedAt: st.parsedAt,
		}
	}
	return rec, nil
}

// sourceOnly is the row of a content that was not (fully) extracted: its size, a hash of its bytes (empty when they
// were not read) and the given status (source_only or partial_timeout), at the adapter's version so that it is not
// extracted again until the version changes.
func sourceOnly(oid core.ContentOID, size int, sha string, st *stamp, status doc.ParseStatus) *store.ContentRecord {
	return &store.ContentRecord{
		OID: oid, AdapterID: string(st.adapter), AdapterVersion: st.version, ByteSize: size,
		NormalizedSHA256: sha, ParseStatus: string(status), ParseMS: st.parseMS, ParsedAt: st.parsedAt,
	}
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// validate checks the enumerated values the store rejects.
func validate(out *contract.Output) error {
	c := &out.Content
	if c.TitleSource != "" {
		if err := c.TitleSource.Validate(); err != nil {
			return err
		}
	}
	if c.LineEndings != "" {
		if err := c.LineEndings.Validate(); err != nil {
			return err
		}
	}
	if c.ParseStatus != "" {
		if err := c.ParseStatus.Validate(); err != nil {
			return err
		}
	}
	if n := len(c.MinHash); n != 0 && n != store.MinHashValues {
		return fmt.Errorf("%d minhash values, want %d or none", n, store.MinHashValues)
	}
	seen := map[int]bool{}
	for i := range out.Sections {
		if seen[out.Sections[i].Ordinal] {
			return fmt.Errorf("two sections with ordinal %d", out.Sections[i].Ordinal)
		}
		seen[out.Sections[i].Ordinal] = true
	}
	for i := range out.Links {
		if err := out.Links[i].Kind.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// asWritten is the target path of a link as written in the content (linkres.Written), independent of where the
// content sits: a content is stored once per blob, and one blob may sit at several paths
// (decisions/m3b-27-path-independent-content.md). The links pass resolves it against the content's path in each
// snapshot (linkres.Join). Mentions, wikilinks and imports carry no directory-relative target and are kept as the
// adapter wrote them.
func asWritten(l *contract.LinkRecord) string {
	switch {
	case l.TargetPath == "", l.Kind.IsMention(), l.Kind == doc.LinkWikilink, l.Kind == doc.LinkImport:
		return l.TargetPath
	}
	return linkres.Written(l.Destination)
}

// facts maps an adapter's facts to the fact rows of the file at path.
func facts(path core.RepoPath, id contract.ID, in []contract.Fact) []store.FactRecord {
	out := make([]store.FactRecord, 0, len(in))
	for _, f := range in {
		rule := f.RuleID
		if rule == "" {
			rule = "adapter:" + string(id)
		}
		out = append(out, store.FactRecord{
			Key: f.Key, Value: f.Value, SourcePath: path.String(), SourceLine: f.Line, RuleID: rule,
		})
	}
	return out
}

// sortFacts orders facts by source path then key and drops a repeated (key, path), keeping the first: the store
// keeps one fact per key and path.
func sortFacts(fs []store.FactRecord) []store.FactRecord {
	slices.SortStableFunc(fs, func(a, b store.FactRecord) int {
		if c := strings.Compare(a.SourcePath, b.SourcePath); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return slices.CompactFunc(fs, func(a, b store.FactRecord) bool { return a.Key == b.Key && a.SourcePath == b.SourcePath })
}
