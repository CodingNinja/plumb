### m2-02-config-env-strip · 2026-11-13 · M2 · Runner also strips inherited GIT_CONFIG_PARAMETERS / GIT_CONFIG_COUNT/KEY_n/VALUE_n
Context: The brief lists the redirecting variables to strip (GIT_DIR, GIT_WORK_TREE, GIT_INDEX_FILE, GIT_OBJECT_DIRECTORY, GIT_ALTERNATE_OBJECT_DIRECTORIES, GIT_COMMON_DIR, GIT_CEILING_DIRECTORIES). When Plumb runs under a git hook or a `git -c …` parent, git also passes config through GIT_CONFIG_PARAMETERS and GIT_CONFIG_COUNT/KEY_n/VALUE_n.
Decision: GitInvocation strips those config-injecting variables too; precedence is inherited (stripped) < contract < TEST-ONLY overrides.
Why: Injected config (for example `core.fsmonitor=true`, `maintenance.auto`) could undo the contract's `-c` flags and break never-break rule 3.
Revisit if: a user-facing need for env-injected git config appears.
