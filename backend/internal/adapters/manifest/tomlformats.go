package manifest

import (
	"path"
	"strings"

	"plumb.app/backend/internal/markdown/toml"
)

// tpath follows a chain of table keys from v.
func tpath(v *toml.Value, keys ...string) (toml.Value, bool) {
	cur := *v
	for _, k := range keys {
		if cur.Kind != toml.Table {
			return toml.Value{}, false
		}
		next, ok := cur.Lookup(k)
		if !ok {
			return toml.Value{}, false
		}
		cur = next
	}
	return cur, true
}

func readTOML(c *collector) (toml.Value, bool) {
	root, err := toml.Parse(c.n.Text)
	if err != nil {
		c.parseError(err)
		return toml.Value{}, false
	}
	return root, true
}

// strFact records the string at keys as a fact.
func strFact(c *collector, root *toml.Value, fact string, keys ...string) {
	if v, ok := tpath(root, keys...); ok && v.Kind == toml.String {
		c.fact(fact, v.Text, v.Line)
	}
}

// parsePyproject reads pyproject.toml: python requirement, build backend,
// the tool that manages the project, scripts, packages and dependencies
// (PEP 621 and Poetry).
func parsePyproject(c *collector) {
	root, ok := readTOML(c)
	if !ok {
		return
	}
	strFact(c, &root, "package.name", "project", "name")
	strFact(c, &root, "python.requires", "project", "requires-python")
	strFact(c, &root, "python.build_backend", "build-system", "build-backend")
	for _, tool := range []string{"poetry", "uv", "pdm", "hatch"} {
		if v, ok := tpath(&root, "tool", tool); ok {
			c.fact("package_manager", tool, v.Line)
			break
		}
	}
	if v, ok := tpath(&root, "project", "dependencies"); ok {
		for _, it := range v.Items {
			if it.Kind == toml.String {
				pythonDep(c, it.Text, it.Line)
			}
		}
	}
	if v, ok := tpath(&root, "project", "optional-dependencies"); ok {
		for _, g := range v.Fields {
			for _, it := range g.Value.Items {
				if it.Kind == toml.String {
					pythonDep(c, it.Text, it.Line)
				}
			}
		}
	}
	if v, ok := tpath(&root, "project", "scripts"); ok {
		for _, f := range v.Fields {
			if f.Value.Kind == toml.String {
				c.fact("script:"+f.Key, f.Value.Text, f.Line)
			}
		}
	}
	if v, ok := tpath(&root, "tool", "poetry", "dependencies"); ok {
		for _, f := range v.Fields {
			if f.Key != "python" {
				c.dep("pypi", strings.ToLower(f.Key), tomlConstraint(&f.Value), f.Line)
			} else {
				c.fact("python.requires", tomlConstraint(&f.Value), f.Line)
			}
		}
	}
	// Module roots: setuptools package lists and Poetry "packages" includes.
	if v, ok := tpath(&root, "tool", "setuptools", "packages"); ok {
		for _, it := range v.Items {
			if it.Kind == toml.String {
				c.root(it.Text, strings.ReplaceAll(it.Text, ".", "/"), it.Line)
			}
		}
	}
	if v, ok := tpath(&root, "tool", "poetry", "packages"); ok {
		for _, it := range v.Items {
			inc, ok := it.Lookup("include")
			if !ok || inc.Kind != toml.String {
				continue
			}
			from := ""
			if f, ok := it.Lookup("from"); ok && f.Kind == toml.String {
				from = f.Text
			}
			c.root(inc.Text, path.Join(from, inc.Text), inc.Line)
		}
	}
}

// tomlConstraint is the version requirement of a dependency value: the string
// itself, or the "version" of a table; "" for git and path dependencies.
func tomlConstraint(v *toml.Value) string {
	if v.Kind == toml.String {
		return v.Text
	}
	if ver, ok := v.Lookup("version"); ok && v.Kind == toml.Table && ver.Kind == toml.String {
		return ver.Text
	}
	return ""
}

// parseCargo reads Cargo.toml: package name, rust-version, edition,
// workspace members and the dependency tables.
func parseCargo(c *collector) {
	root, ok := readTOML(c)
	if !ok {
		return
	}
	c.fact("package_manager", "cargo", 0)
	strFact(c, &root, "package.name", "package", "name")
	strFact(c, &root, "rust.version", "package", "rust-version")
	strFact(c, &root, "rust.edition", "package", "edition")
	if v, ok := tpath(&root, "workspace", "members"); ok {
		for _, it := range v.Items {
			if it.Kind == toml.String {
				c.root(it.Text, it.Text, it.Line)
			}
		}
	}
	tables := [][]string{{"dependencies"}, {"dev-dependencies"}, {"build-dependencies"}, {"workspace", "dependencies"}}
	for _, t := range tables {
		v, ok := tpath(&root, t...)
		if !ok {
			continue
		}
		for _, f := range v.Fields {
			c.dep("cargo", f.Key, tomlConstraint(&f.Value), f.Line)
		}
	}
}
