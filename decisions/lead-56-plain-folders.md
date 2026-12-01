# lead-56: plain folders are in v1 (PO 2026-11-26)

The spec already says Plumb works on a plain folder with history off (onboarding "No git history here", git_common_dir NULL, §10.2 gitignore matcher), but no plan carried it: every plan from M2 on built the git path only. The PO asked for it (real note folders are not git repos). Added to MP: mp-19 (reposource/plain + Go gitignore matcher) and mp-20 (daemon, discovery, indexer and history ops end to end). mp-18 acceptance now depends on mp-20. The app-side onboarding notice stays with M7c (onboarding).
