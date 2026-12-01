# m3a-20: manifest adapter choices

## Context
APP_DESIGN 10.4 (manifest row), 9.1 (facts: key, value, source_line, rule_id) and 10.10 (module roots from manifests). The Output of the adapter contract has no diagnostics field and no subsystem record.

## Decision
- One parser per format, rule id `manifest.<format>@1` (package-json, pnpm-lock, yarn-lock, package-lock, bun-lockb, nvmrc, node-version, tool-versions, python-version, requirements, gemfile, pyproject, cargo, go-mod, package-swift, makefile, justfile, dockerfile, gradle, cmake). Match is by base name only, score 60 (above markdown 10 and source 20). Nothing is executed; Package.swift, Gradle and CMake are read by pattern with comments masked.
- Fact keys: `package_manager` (+ `.version`; lock file presence has line 0), `package.name`, `node.version`, `python.version`, `ruby.version`, `go.version`, `go.toolchain`, `go.module`, `java.version`, `kotlin.version`, `rust.version`, `rust.edition`, `python.requires`, `engines.<name>`, `swift.tools`, `cmake.minimum`, `cxx.standard`, `script:<name>`, `make:<target>`, `just:<recipe>`, `docker.base_image` (first real FROM, as written, tag kept) and `docker.stage:<alias or number>`. A leading `v` is stripped from node pins only.
- Within one file the first fact for a key wins; later ones (and duplicate dependency keys) become `Diagnostic`s (`fact_conflict`, `duplicate_entity`, `parse_error`). The contract Output has no diagnostics field, so `Adapter.Read` returns `Result{Output, Diagnostics}` and `Extract` returns the Output alone; the caller that wants diagnostics calls `Read`. Revisit if the contract grows a field.
- Dependencies are `dependency` entities keyed `<ecosystem>:<name>` (npm, pypi, gem, cargo, go, swiftpm, maven, cmake), Value = the constraint as written. Scripts and make/just targets are also symbols of kind `script` / `make_target`.
- Module roots (subsystem roots, 10.10) are facts `module_root:<name>` whose value is the repository-relative directory (`.` for the repo root): SwiftPM targets (`path:` or `Sources/<name>`, `Tests/<name>` for test targets), npm workspaces globs (the glob is kept), Cargo workspace members, the go.mod module, pyproject setuptools packages and Poetry includes, CMake add_library/add_executable (the file's directory), Gradle include. There is no subsystem record in the Output; M4 derives subsystems from these facts.
- Ranges are the whole line (original byte offsets via the offset map).

## Why
Facts are keyed unique per (snapshot, key, source_path), so one fact per key per file. Facts for roots keep the Output contract unchanged.

## Revisit if
The contract adds a subsystem-root record or diagnostics field; a real repository needs `settings.gradle` or `pnpm-workspace.yaml` (not in the 10.4 row).
