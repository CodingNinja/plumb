; Plumb symbol tags for JavaScript. Derived from tree-sitter-javascript
; queries/tags.scm (MIT, Copyright (c) 2014 Max Brunsfeld; see
; LICENSE-javascript), rewritten to the capture convention in ../README.md.

(function_declaration
  name: (identifier) @name) @definition.function

(generator_function_declaration
  name: (identifier) @name) @definition.function

(class_declaration
  name: (identifier) @name) @definition.class

(method_definition
  name: [(property_identifier) (private_property_identifier)] @name) @definition.method

(field_definition
  property: [(property_identifier) (private_property_identifier)] @name
  value: (_)? @body) @definition.field

; Top-level functions bound to a name: const f = () => ..., const g = function () {...}.
(program
  (lexical_declaration
    (variable_declarator
      name: (identifier) @name
      value: [(arrow_function body: (_) @body)
              (function_expression body: (_) @body)]) @definition.function))

(program
  (export_statement
    declaration: (lexical_declaration
      (variable_declarator
        name: (identifier) @name
        value: [(arrow_function body: (_) @body)
                (function_expression body: (_) @body)]) @definition.function)))

; Other top-level constants.
(program
  (lexical_declaration
    "const"
    (variable_declarator
      name: (identifier) @name
      value: (_) @body) @definition.const))

(program
  (export_statement
    declaration: (lexical_declaration
      "const"
      (variable_declarator
        name: (identifier) @name
        value: (_) @body) @definition.const)))
