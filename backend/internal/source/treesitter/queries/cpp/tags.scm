; Plumb symbol tags for C++. Derived from tree-sitter-cpp and tree-sitter-c
; queries/tags.scm (MIT, Copyright (c) 2014 Max Brunsfeld; see LICENSE-cpp and
; LICENSE-c), rewritten to the capture convention in ../README.md. A qualified
; @name (a::B::f) names its own container.

(function_definition
  declarator: (function_declarator
    declarator: [(identifier) (field_identifier) (qualified_identifier)
                 (operator_name) (destructor_name)] @name)) @definition.function

(function_definition
  declarator: [(pointer_declarator
                 declarator: (function_declarator
                   declarator: [(identifier) (field_identifier) (qualified_identifier)
                                (operator_name)] @name))
               (reference_declarator
                 (function_declarator
                   declarator: [(identifier) (field_identifier) (qualified_identifier)
                                (operator_name)] @name))]) @definition.function

; Declarations (prototypes) at namespace scope.
(translation_unit
  (declaration
    declarator: (function_declarator
      declarator: [(identifier) (qualified_identifier) (operator_name)] @name)) @definition.function)

(declaration_list
  (declaration
    declarator: (function_declarator
      declarator: [(identifier) (qualified_identifier) (operator_name)] @name)) @definition.function)

(field_declaration_list
  [(declaration
     declarator: (function_declarator
       declarator: [(identifier) (operator_name) (destructor_name)] @name))
   (field_declaration
     declarator: (function_declarator
       declarator: [(field_identifier) (operator_name) (destructor_name)] @name))] @definition.method)

(field_declaration_list
  (field_declaration
    declarator: [(pointer_declarator
                   declarator: (function_declarator
                     declarator: [(field_identifier) (operator_name)] @name))
                 (reference_declarator
                   (function_declarator
                     declarator: [(field_identifier) (operator_name)] @name))]) @definition.method)

(class_specifier
  name: [(type_identifier) (qualified_identifier) (template_type)] @name
  body: (_)) @definition.class

(struct_specifier
  name: [(type_identifier) (qualified_identifier) (template_type)] @name
  body: (_)) @definition.struct

(union_specifier
  name: [(type_identifier) (qualified_identifier)] @name
  body: (_)) @definition.struct

(enum_specifier
  name: [(type_identifier) (qualified_identifier)] @name
  body: (_)) @definition.enum

(type_definition
  declarator: (type_identifier) @name) @definition.type

(alias_declaration
  name: (type_identifier) @name
  type: (_) @body) @definition.type

(concept_definition
  name: (identifier) @name) @definition.type

(preproc_def
  name: (identifier) @name
  value: (_)? @body) @definition.macro

(preproc_function_def
  name: (identifier) @name
  value: (_)? @body) @definition.macro

; Namespace-scope const and constexpr objects.
(translation_unit
  (declaration
    (type_qualifier) @_qualifier
    declarator: (init_declarator
      declarator: (identifier) @name
      value: (_) @body)
    (#any-of? @_qualifier "const" "constexpr" "constinit")) @definition.const)

(declaration_list
  (declaration
    (type_qualifier) @_qualifier
    declarator: (init_declarator
      declarator: (identifier) @name
      value: (_) @body)
    (#any-of? @_qualifier "const" "constexpr" "constinit")) @definition.const)

(field_declaration_list
  (field_declaration
    declarator: [(field_identifier) @name
                 (array_declarator declarator: (field_identifier) @name)
                 (pointer_declarator declarator: (field_identifier) @name)
                 (reference_declarator (field_identifier) @name)]
    default_value: (_)? @body) @definition.field)

(namespace_definition
  name: [(namespace_identifier) (nested_namespace_specifier)] @name) @scope.namespace
