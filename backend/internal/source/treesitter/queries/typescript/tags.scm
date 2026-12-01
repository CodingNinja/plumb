; Plumb symbol tags for TypeScript and TSX. Derived from tree-sitter-typescript
; and tree-sitter-javascript queries/tags.scm (MIT, Copyright (c) 2017 and
; 2014 Max Brunsfeld; see LICENSE-typescript and LICENSE-javascript),
; rewritten to the capture convention in ../README.md.

(function_declaration
  name: (identifier) @name) @definition.function

(generator_function_declaration
  name: (identifier) @name) @definition.function

(function_signature
  name: (identifier) @name) @definition.function

(class_declaration
  name: (type_identifier) @name) @definition.class

(abstract_class_declaration
  name: (type_identifier) @name) @definition.class

(method_definition
  name: [(property_identifier) (private_property_identifier)] @name) @definition.method

(method_signature
  name: [(property_identifier) (private_property_identifier)] @name) @definition.method

(abstract_method_signature
  name: [(property_identifier) (private_property_identifier)] @name) @definition.method

(public_field_definition
  name: [(property_identifier) (private_property_identifier)] @name
  value: (_)? @body) @definition.field

(property_signature
  name: [(property_identifier) (private_property_identifier)] @name) @definition.field

(interface_declaration
  name: (type_identifier) @name) @definition.interface

(type_alias_declaration
  name: (type_identifier) @name
  value: (_) @body) @definition.type

(enum_declaration
  name: (identifier) @name) @definition.enum

(module
  name: [(identifier) (string)] @name) @scope.namespace

(internal_module
  name: [(identifier) (nested_identifier)] @name) @scope.namespace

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
