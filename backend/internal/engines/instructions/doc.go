// Package instructions is the pure instruction-stack engine (APP_DESIGN §10.8, rule instructions.stack@1, layer L1).
// Given the agent conventions, the instruction files of one snapshot (with their scope globs, layers and resolved
// @imports) and a few flags it returns, per agent and directory, the effective stack of instruction files the agent
// reads there, with a token estimate and the imports that do not resolve. It also gives the directive key and the
// origin (human, agent, unknown) of a directive from the commit that last changed its line.
//
// It never reads the store, git or the clock: the adapter in indexer/derive (eng_instructions.go) builds the
// inputs. Output is sorted, so the same input always gives the same stacks.
package instructions
