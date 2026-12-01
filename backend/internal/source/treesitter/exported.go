//go:build cgo

package treesitter

import (
	"strings"
	"unicode"
	"unicode/utf8"

	ts "github.com/tree-sitter/go-tree-sitter"

	"plumb.app/backend/internal/source/contract"
)

// exported decides whether e is part of its module's public surface, by each
// language's rule (decisions/m3a-09-symbol-rules.md). nil means the language
// or this extractor cannot tell.
func (x *extraction) exported(e *entry) *bool {
	switch x.g.spec.lang {
	case contract.Swift:
		return x.swiftExported(e)
	case contract.TypeScript, contract.TSX, contract.JavaScript:
		return x.scriptExported(e)
	case contract.Python:
		return pythonExported(e)
	case contract.Go:
		r, _ := utf8.DecodeRuneInString(e.name)
		return new(unicode.IsUpper(r))
	case contract.Rust:
		return x.rustExported(e)
	case contract.C:
		return x.cExported(e)
	case contract.CPP:
		return x.cppExported(e)
	default:
		return nil
	}
}

// childOfKind returns n's first named child of the given kind.
func childOfKind(n *ts.Node, kind string) *ts.Node {
	for i := range n.NamedChildCount() {
		if c := n.NamedChild(i); c.Kind() == kind {
			return c
		}
	}
	return nil
}

// Swift: public and open are exported; private, fileprivate, internal and
// package are not; with no modifier a member takes its protocol's or
// extension's visibility, and anything else is internal.
func (x *extraction) swiftExported(e *entry) *bool {
	if mods := childOfKind(&e.node, "modifiers"); mods != nil {
		var seen, public bool
		for i := range mods.NamedChildCount() {
			m := mods.NamedChild(i)
			if m.Kind() != "visibility_modifier" {
				continue
			}
			seen = true
			v := x.text(m)
			if strings.HasPrefix(v, "public") || strings.HasPrefix(v, "open") {
				public = true
			}
		}
		if seen {
			return new(public)
		}
	}
	if p := e.parent; p != nil && (p.kind == contract.SymbolProtocol || p.scope == roleScopeType) {
		if p.exported != nil {
			return p.exported
		}
	}
	if e.scope == roleScopeType {
		return nil
	}
	return new(false)
}

// TypeScript and JavaScript: a top-level declaration is exported when it is
// in an export statement; a member is exported when its type is, unless it is
// private, protected or #private.
func (x *extraction) scriptExported(e *entry) *bool {
	if p := e.parent; p != nil && !p.isScope() {
		if e.nameNode.Kind() == "private_property_identifier" {
			return new(false)
		}
		if m := childOfKind(&e.node, "accessibility_modifier"); m != nil && x.text(m) != "public" {
			return new(false)
		}
		return p.exported
	}
	n := e.node.Parent()
	for range 2 {
		if n == nil {
			break
		}
		if n.Kind() == "export_statement" {
			return new(true)
		}
		n = n.Parent()
	}
	return new(false)
}

// Python: a name with one leading underscore (not a __dunder__) is private,
// and so is everything inside a private class.
func pythonExported(e *entry) *bool {
	dunder := strings.HasPrefix(e.name, "__") && strings.HasSuffix(e.name, "__")
	private := strings.HasPrefix(e.name, "_") && !dunder
	if private {
		return new(false)
	}
	if p := e.parent; p != nil && p.exported != nil && !*p.exported {
		return new(false)
	}
	return new(true)
}

// Rust: exactly `pub` is exported (pub(crate) and the like are not); trait
// items take the trait's visibility; trait-impl items cannot be told here.
func (x *extraction) rustExported(e *entry) *bool {
	if v := childOfKind(&e.node, "visibility_modifier"); v != nil {
		return new(x.text(v) == "pub")
	}
	if p := e.parent; p != nil {
		switch {
		case p.kind == contract.SymbolInterface:
			return p.exported
		case p.scope == roleScopeType && p.node.ChildByFieldName("trait") != nil:
			return nil
		}
	}
	if e.isScope() {
		return nil
	}
	return new(false)
}

func (x *extraction) hasStatic(n *ts.Node) bool {
	for i := range n.NamedChildCount() {
		if c := n.NamedChild(i); c.Kind() == "storage_class_specifier" && x.text(c) == "static" {
			return true
		}
	}
	return false
}

// C: functions and constants have external linkage unless static; for types,
// fields and macros C has no notion of exported.
func (x *extraction) cExported(e *entry) *bool {
	switch e.kind {
	case contract.SymbolFunction, contract.SymbolConst:
		return new(!x.hasStatic(&e.node))
	default:
		return nil
	}
}

// C++: nothing in an anonymous namespace is exported; a member is exported
// when it is public and its class is; at namespace scope functions and
// constants are exported unless static, and types are exported. Out-of-line
// member definitions and macros cannot be told here.
func (x *extraction) cppExported(e *entry) *bool {
	for p := e.node.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == "namespace_definition" && p.ChildByFieldName("name") == nil {
			return new(false)
		}
	}
	if p := e.parent; p != nil && !p.isScope() {
		if !x.cppPublicMember(e) {
			return new(false)
		}
		return p.exported
	}
	switch e.kind {
	case contract.SymbolMacro, contract.SymbolMethod:
		return nil
	case contract.SymbolFunction, contract.SymbolConst:
		return new(!x.hasStatic(&e.node))
	default:
		if e.isScope() {
			return nil
		}
		return new(true)
	}
}

// cppPublicMember applies the last access specifier before e in its class
// body (class members default to private, struct and union members to public).
func (x *extraction) cppPublicMember(e *entry) bool {
	member := e.node
	list := member.Parent()
	for list != nil && list.Kind() != "field_declaration_list" {
		member = *list
		list = list.Parent()
	}
	if list == nil {
		return true
	}
	access := "public"
	if owner := list.Parent(); owner != nil && owner.Kind() == "class_specifier" {
		access = "private"
	}
	for i := range list.NamedChildCount() {
		c := list.NamedChild(i)
		if c.Id() == member.Id() {
			break
		}
		if c.Kind() == "access_specifier" {
			access = x.text(c)
		}
	}
	return access == "public"
}
