package pipeline

import (
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/derive"
)

// NewerThan reports whether v names a version higher than cur's anywhere: the pipeline's, an adapter's or a derive
// engine's. A cold index recorded such versions only if a NEWER Plumb made it, so this build must not write over it
// (ix-01). A name cur does not know (an engine or adapter this build lacks) is not newer by itself: removing one
// re-derives, which is lossless.
func (v Versions) NewerThan(cur Versions) bool {
	if v.Engine > cur.Engine {
		return true
	}
	for id, n := range v.Adapters {
		if c, ok := cur.Adapters[id]; ok && n > c {
			return true
		}
	}
	for name, n := range v.Engines {
		if c, ok := cur.Engines[name]; ok && n > c {
			return true
		}
	}
	return false
}

// BuiltinVersions are the versions a job planned now would carry with the built-in derive catalogue and sel's
// adapters (nil: the default selector), without opening a repository. It is what the stored versions of an index
// are compared with before a pipeline exists.
func BuiltinVersions(sel content.Selector) (Versions, error) {
	if sel == nil {
		var err error
		if sel, err = DefaultSelector(); err != nil {
			return Versions{}, err
		}
	}
	v := Versions{Engine: EngineVersion, Adapters: sel.Versions(), Engines: map[string]int{}}
	for _, e := range derive.Catalogue() {
		if e != nil {
			s := e.Spec()
			v.Engines[s.Name] = s.Version
		}
	}
	return v, nil
}
