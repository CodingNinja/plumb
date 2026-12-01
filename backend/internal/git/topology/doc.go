// Package topology reads the shape of a repository from git: its refs (RefReader), its worktrees (WorktreeReader),
// whether paths are ignored (IgnoreOracle) and how commits relate (MergeChecker). Every command goes through a
// contract.Runner, so the read-only allowlist, budgets and environment rules of the runner apply (§10.1, §10.2).
package topology
