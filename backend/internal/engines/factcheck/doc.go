// Package factcheck is the pure producer of instructions.command_mismatch@1 and consistency.toolchain_mismatch@1
// (APP_DESIGN §10.5, §15.4): a command a guide or agent file tells the reader to run that the repository's own
// facts contradict (a script, make or just target that does not exist, or another package manager than the repo
// uses), and a toolchain version a guide claims (Node, Go, Swift, Python) that differs from the manifest facts
// (.nvmrc, engines, go.mod, Package.swift, pyproject). It reads only the values it is given (documents, the
// missing_command mentions the link resolver found, the facts); candidates are findings with evidence. Agent
// files get severity high, which the findings engine raises to critical (the instruction-file +1).
package factcheck
