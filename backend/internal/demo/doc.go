// Package demo composes plumbd -mode demo: the demo host (package host) with every registered area. Each area
// lives in its own file of this package (register_reader.go, register_shell.go, …) whose init() calls Register,
// so areas are added without touching a shared file. The world the areas serve is the committed fixtures-demo
// (package world); demo data never comes from anywhere else (BUILD_PROMPT rule 8).
package demo
