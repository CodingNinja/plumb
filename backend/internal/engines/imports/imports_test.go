package imports

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func specs(im []Import) []string {
	out := make([]string, len(im))
	for i := range im {
		out[i] = im[i].Spec
	}
	return out
}

func eq(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %q want %q", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: got %q want %q", what, got, want)
		}
	}
}

func TestParseEachLanguage(t *testing.T) {
	eq(t, "go", specs(Parse(LangGo, []byte("package a\n\n// import \"no\"\nimport \"fmt\"\nimport (\n\tx \"example.com/m/b\"\n\t_ \"github.com/lib/pq\"\n)\nfunc f() { _ = `import \"late\"` }\n"))),
		[]string{"fmt", "example.com/m/b", "github.com/lib/pq"})
	eq(t, "swift", specs(Parse(LangSwift, []byte("import Foundation\n@testable import PlumbCore\nimport struct Billing.Invoice\n// import Nope\n"))),
		[]string{"Foundation", "PlumbCore", "Billing"})
	eq(t, "ts", specs(Parse(LangTS, []byte("import a from './a'\nimport {\n  b,\n} from \"../lib/b.js\"\nimport './side.css'\nexport * from './c'\nconst d = require('lodash')\nconst e = await import('@scope/pkg/sub')\n"))),
		[]string{"./a", "../lib/b.js", "./side.css", "./c", "lodash", "@scope/pkg/sub"})
	eq(t, "python", specs(Parse(LangPython, []byte("import os, redis.client as rc\nfrom . import util, models as m\nfrom ..core.db import (\n  x)\n# import nope\n"))),
		[]string{"os", "redis.client", ".util", ".models", "..core.db"})
	if GoModule([]byte("// c\nmodule plumb.app/backend // x\n\ngo 1.26\n")) != "plumb.app/backend" {
		t.Fatal("GoModule")
	}
}

func TestResolveAndEdges(t *testing.T) {
	r := NewResolver([]string{
		"backend/go.mod", "backend/internal/store/store.go", "backend/internal/store/a_test.go", "backend/cmd/main.go",
		"Pkg/Sources/Billing/Invoice.swift", "Pkg/Sources/Billing/Tax.swift", "Pkg/Sources/App/App.swift",
		"web/src/app.ts", "web/src/lib/b.ts", "web/src/c/index.tsx",
		"py/app/main.py", "py/app/util.py", "py/app/core/__init__.py", "py/app/core/db.py",
	}, map[string]string{"backend": "plumb.app/backend"})
	cases := []struct {
		lang, from, spec string
		want             Target
	}{
		{LangGo, "backend/cmd/main.go", "plumb.app/backend/internal/store", Target{File: "backend/internal/store/store.go"}},
		{LangGo, "backend/cmd/main.go", "fmt", Target{}},
		{LangGo, "backend/cmd/main.go", "github.com/lib/pq", Target{Package: "github.com/lib/pq"}},
		{LangSwift, "Pkg/Sources/App/App.swift", "Billing", Target{File: "Pkg/Sources/Billing/Invoice.swift"}},
		{LangSwift, "Pkg/Sources/Billing/Tax.swift", "Billing", Target{}},
		{LangSwift, "Pkg/Sources/App/App.swift", "SwiftUI", Target{}},
		{LangSwift, "Pkg/Sources/App/App.swift", "Sparkle", Target{Package: "Sparkle"}},
		{LangTS, "web/src/app.ts", "./lib/b.js", Target{File: "web/src/lib/b.ts"}},
		{LangTS, "web/src/app.ts", "./c", Target{File: "web/src/c/index.tsx"}},
		{LangTS, "web/src/app.ts", "@scope/pkg/sub", Target{Package: "@scope/pkg"}},
		{LangTS, "web/src/app.ts", "node:fs", Target{}},
		{LangTS, "web/src/app.ts", "./missing", Target{}},
		{LangPython, "py/app/main.py", ".util", Target{File: "py/app/util.py"}},
		{LangPython, "py/app/core/db.py", "..util", Target{File: "py/app/util.py"}},
		{LangPython, "py/app/main.py", "core.db", Target{File: "py/app/core/db.py"}},
		{LangPython, "py/app/main.py", "app.core", Target{File: "py/app/core/__init__.py"}},
		{LangPython, "py/app/main.py", "redis.client", Target{Package: "redis"}},
		{LangPython, "py/app/main.py", "os.path", Target{}},
	}
	for _, c := range cases {
		if got := r.Resolve(c.lang, c.from, c.spec); got != c.want {
			t.Errorf("%s %s %q: got %+v want %+v", c.lang, c.from, c.spec, got, c.want)
		}
	}
	es := r.Edges([]File{{Path: "web/src/app.ts", Lang: LangTS, Src: []byte("import b from './lib/b'\nimport b2 from './lib/b.js'\nimport _ from 'lodash'\n")}})
	if len(es) != 2 || es[0].Dst != (engine.Node{Kind: engine.NodeDependency, ID: "lodash"}) ||
		es[1].Dst != (engine.Node{Kind: engine.NodeFile, ID: "web/src/lib/b.ts"}) || es[1].Evidence.StartLine != 1 || es[1].Type != engine.EdgeDependsOn {
		t.Fatalf("edges %+v", es)
	}
}
