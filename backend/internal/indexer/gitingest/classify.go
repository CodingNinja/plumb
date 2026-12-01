package gitingest

import (
	"path"
	"strings"
	"sync"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/adapters/registry"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	srccontract "plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// Class is how the index classifies one file: its role, its programming language (source and test files) and the
// adapter that handles it. Adapter and Language are empty when none applies.
type Class struct {
	Kind     store.FileKind
	Language string
	Adapter  string
}

// builtin is the registry the classifier asks; built once, it is read-only.
var builtin = sync.OnceValues(registry.NewBuiltin)

// Classify classifies a file from the built-in adapter registry: the adapter with the best match for the path and
// sniff (the first bytes of the file, nil when only the path is at hand) decides the kind. A file no adapter
// handles is an asset (binary media, fonts, archives, documents) or other. The table is in
// decisions/m3b-24-file-kinds.md.
func Classify(p core.RepoPath, sniff []byte) Class {
	reg, err := builtin()
	if err != nil {
		return Class{Kind: store.FileOther} // the built-in set is a compile-time constant; New cannot fail
	}
	a, ok := reg.Select(p, contract.Sniff(sniff))
	if !ok {
		return Class{Kind: extensionKind(p)}
	}
	c := Class{Kind: adapterKind(a.ID()), Adapter: string(a.ID())}
	if a.ID() == contract.Source || a.ID() == contract.Tests {
		if lang, ok := srccontract.LanguageOf(p); ok {
			c.Language = string(lang)
		}
	}
	return c
}

// classify returns the file kind of a path (no bytes at hand).
func classify(p core.RepoPath) store.FileKind { return Classify(p, nil).Kind }

func adapterKind(id contract.ID) store.FileKind {
	switch id {
	case contract.Markdown, contract.AgentInstructions, contract.ADR, contract.Mermaid:
		return store.FileKnowledge
	case contract.Source:
		return store.FileSource
	case contract.Tests:
		return store.FileTest
	case contract.Config, contract.OpenAPI:
		return store.FileConfig
	case contract.Manifest:
		return store.FileManifest
	default:
		return store.FileOther
	}
}

var assetExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true, ".ico": true, ".bmp": true,
	".tiff": true, ".heic": true, ".avif": true, ".pdf": true, ".mp3": true, ".wav": true, ".ogg": true,
	".mp4": true, ".mov": true, ".webm": true, ".woff": true, ".woff2": true, ".ttf": true, ".otf": true,
	".zip": true, ".gz": true, ".tar": true, ".tgz": true, ".7z": true, ".xcf": true, ".psd": true, ".sketch": true,
}

func extensionKind(p core.RepoPath) store.FileKind {
	if assetExts[strings.ToLower(path.Ext(p.String()))] {
		return store.FileAsset
	}
	return store.FileOther
}

// snapshotRow is the default snapshot's row of a tree entry.
func snapshotRow(e repo.TreeEntry, avail repo.Availability, size *int64) store.SnapshotFile {
	c := Classify(e.Path, nil)
	return store.SnapshotFile{
		Path: e.Path, Content: e.Blob, Status: store.FileClean, Kind: c.Kind, Language: c.Language, Adapter: c.Adapter,
		Size: size, Availability: avail,
	}
}

// countsLines reports whether the index keeps line counts for the changes of a file of this kind: the kinds that
// documents, revisions and drift read (knowledge, source, test, config, manifest). Assets and other files (logs,
// data, media, anything no adapter claims) are listed with their status and blobs only, and git never reads their
// content for counts (decisions/lead-80-git-walk-only-used-files.md).
func countsLines(k store.FileKind) bool {
	switch k {
	case store.FileKnowledge, store.FileSource, store.FileTest, store.FileConfig, store.FileManifest:
		return true
	default:
		return false
	}
}
