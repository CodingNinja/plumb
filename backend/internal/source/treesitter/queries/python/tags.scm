; Plumb symbol tags for Python. Derived from tree-sitter-python queries/tags.scm
; (MIT, Copyright (c) 2016 Max Brunsfeld; see LICENSE-python), rewritten to the
; capture convention in ../README.md.

(class_definition
  name: (identifier) @name) @definition.class

(function_definition
  name: (identifier) @name) @definition.function

; Module-level assignments are constants; class-level ones are fields.
(module
  (expression_statement
    (assignment
      left: (identifier) @name
      right: (_) @body) @definition.const))

(class_definition
  body: (block
    (expression_statement
      (assignment
        left: (identifier) @name
        right: (_)? @body) @definition.field)))
