; Plumb symbol tags for Rust. Derived from tree-sitter-rust queries/tags.scm
; (MIT, Copyright (c) 2017 Maxim Sokolov; see LICENSE-rust), rewritten to the
; capture convention in ../README.md.

(struct_item
  name: (type_identifier) @name) @definition.struct

(union_item
  name: (type_identifier) @name) @definition.struct

(enum_item
  name: (type_identifier) @name) @definition.enum

(type_item
  name: (type_identifier) @name
  type: (_) @body) @definition.type

(trait_item
  name: (type_identifier) @name) @definition.interface

(function_item
  name: (identifier) @name) @definition.function

(function_signature_item
  name: (identifier) @name) @definition.function

(const_item
  name: (identifier) @name
  value: (_)? @body) @definition.const

(static_item
  name: (identifier) @name
  value: (_)? @body) @definition.const

(macro_definition
  name: (identifier) @name) @definition.macro

(field_declaration_list
  (field_declaration
    name: (field_identifier) @name) @definition.field)

; impl blocks and modules are not symbols but name their members' container.
(impl_item
  type: [(type_identifier) @name
         (generic_type type: (type_identifier) @name)
         (scoped_type_identifier name: (type_identifier) @name)]) @scope.type

(mod_item
  name: (identifier) @name) @scope.namespace
