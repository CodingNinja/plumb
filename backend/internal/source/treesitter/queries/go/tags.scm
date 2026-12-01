; Plumb symbol tags for Go. Derived from tree-sitter-go queries/tags.scm (MIT,
; Copyright (c) 2014 Max Brunsfeld; see LICENSE-go), rewritten to the capture
; convention in ../README.md.

(function_declaration
  name: (identifier) @name) @definition.function

(method_declaration
  receiver: (parameter_list
    (parameter_declaration
      type: [(type_identifier) @container
             (pointer_type (type_identifier) @container)
             (generic_type type: (type_identifier) @container)
             (pointer_type (generic_type type: (type_identifier) @container))]))
  name: (field_identifier) @name) @definition.method

; A struct's body is its field list; other types have no body, so the whole
; spec is the signature.
(type_spec
  name: (type_identifier) @name
  type: (struct_type (field_declaration_list) @body)) @definition.struct

(type_spec
  name: (type_identifier) @name
  type: (interface_type)) @definition.interface

(type_spec
  name: (type_identifier) @name) @definition.type

(type_alias
  name: (type_identifier) @name) @definition.type

(source_file
  (const_declaration
    (const_spec
      name: (identifier) @name
      value: (_)? @body) @definition.const))

(field_declaration_list
  (field_declaration
    name: (field_identifier) @name) @definition.field)

(interface_type
  (method_elem
    name: (field_identifier) @name) @definition.method)
