package manifest

import (
	"strings"

	srccontract "plumb.app/backend/internal/source/contract"
)

// parsePackageJSON reads package.json: scripts, engines, packageManager,
// volta, workspaces and the four dependency maps.
func parsePackageJSON(c *collector) {
	root, err := parseJSON(c.n.Text)
	if err != nil {
		c.parseError(err)
		return
	}
	if root.kind != 'o' {
		return
	}
	for i := range root.fields {
		f := &root.fields[i]
		line := c.lineAt(f.off)
		switch f.key {
		case "name":
			if f.val.kind == 's' {
				c.fact("package.name", f.val.str, line)
			}
		case "packageManager":
			if f.val.kind == 's' {
				name, version, _ := strings.Cut(f.val.str, "@")
				version, _, _ = strings.Cut(version, "+")
				c.fact("package_manager", name, line)
				if version != "" {
					c.fact("package_manager.version", version, line)
				}
			}
		case "engines":
			for j := range f.val.fields {
				e := &f.val.fields[j]
				if e.val.kind == 's' {
					c.fact("engines."+e.key, e.val.str, c.lineAt(e.off))
				}
			}
		case "volta":
			if v, ok := f.val.get("node"); ok && v.kind == 's' {
				c.fact("node.version", v.str, c.lineAt(v.off))
			}
		case "scripts":
			for j := range f.val.fields {
				s := &f.val.fields[j]
				if s.val.kind != 's' {
					continue
				}
				l := c.lineAt(s.off)
				before := len(c.out.Facts)
				c.fact("script:"+s.key, s.val.str, l)
				if len(c.out.Facts) > before {
					c.symbol(srccontract.SymbolScript, s.key, s.val.str, l)
				}
			}
		case "workspaces":
			globs := f.val
			if g, ok := f.val.get("packages"); ok {
				globs = g
			}
			for j := range globs.items {
				if g := globs.items[j]; g.kind == 's' {
					c.root(g.str, g.str, c.lineAt(g.off))
				}
			}
		case "dependencies", "devDependencies", "peerDependencies", "optionalDependencies":
			for j := range f.val.fields {
				d := &f.val.fields[j]
				if d.val.kind == 's' {
					c.dep("npm", d.key, d.val.str, c.lineAt(d.off))
				}
			}
		}
	}
}
