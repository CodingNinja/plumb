; Plumb symbol tags for C. Derived from tree-sitter-c queries/tags.scm (MIT,
; Copyright (c) 2014 Max Brunsfeld; see LICENSE-c), rewritten to the capture
; convention in ../README.md.

(function_definition
  declarator: (function_declarator
    declarator: (identifier) @name)) @definition.function

(function_definition
  declarator: (pointer_declarator
    declarator: (function_declarator
      declarator: (identifier) @name))) @definition.function

; Prototypes at file scope.
(translation_unit
  (declaration
    declarator: (function_declarator
      declarator: (identifier) @name)) @definition.function)

(translation_unit
  (declaration
    declarator: (pointer_declarator
      declarator: (function_declarator
        declarator: (identifier) @name))) @definition.function)

(struct_specifier
  name: (type_identifier) @name
  body: (_)) @definition.struct

(union_specifier
  name: (type_identifier) @name
  body: (_)) @definition.struct

(enum_specifier
  name: (type_identifier) @name
  body: (_)) @definition.enum

(type_definition
  declarator: (type_identifier) @name) @definition.type

(preproc_def
  name: (identifier) @name
  value: (_)? @body) @definition.macro

(preproc_function_def
  name: (identifier) @name
  value: (_)? @body) @definition.macro

; File-scope const objects.
(translation_unit
  (declaration
    (type_qualifier) @_qualifier
    declarator: (init_declarator
      declarator: (identifier) @name
      value: (_) @body)
    (#eq? @_qualifier "const")) @definition.const)

(field_declaration_list
  (field_declaration
    declarator: [(field_identifier) @name
                 (array_declarator declarator: (field_identifier) @name)
                 (pointer_declarator declarator: (field_identifier) @name)]) @definition.field)
