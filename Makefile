# The only interface agents need (APP_DESIGN §8.9). Every target prints its command, pipes xcodebuild through
# xcbeautify, keeps raw logs in .build/logs/<target>.log and exits non-zero on failure.
SHELL := /bin/bash -o pipefail
TOPLEVEL := $(shell git rev-parse --show-toplevel)
WT_ID := $(shell printf '%s' "$(TOPLEVEL)" | shasum | cut -c1-8)
export WT_ID
export PLUMB_DATA_DIR := $(TOPLEVEL)/.build/plumb-data
DD := .build/dd
LOGS := .build/logs
PROJECT := clients/apple/Plumb.xcodeproj
HAS_TEAM := $(shell grep -qs '^DEVELOPMENT_TEAM' clients/apple/Config/Signing.local.xcconfig && echo yes)
IOS_SIGNING := $(if $(HAS_TEAM),,CODE_SIGN_IDENTITY=- CODE_SIGNING_ALLOWED=YES CODE_SIGNING_REQUIRED=YES)
PROFILE ?= small
SUITE ?=

.PHONY: doctor bootstrap gen test test-backend lint-backend cross-backend test-apple-pkg test-entropy test-mac test-ios test-mcp ui ui-ios fixtures eval-replay eval-device \
        fixtures-check spike-hook daemon-stop accept-m2 accept-m3b accept-m4 accept-m5 perf-m5 test-pkg lint perf bench-index bench-index-dry bench-index-wait release release-check clean approve-golden logs \
        demo-bin demo demo-data demo-check test-apple-demo test-content test-content-nocgo test-shell lint-shell \
        lint-apple test-reader-demo ui-reader ui-today try-reader try-app try-real test-real test-shell-real accept-mp \
        plumb-bin accept-m8a install uninstall

logs:
	@mkdir -p $(LOGS)

doctor:
	@scripts/doctor.sh

bootstrap: logs
	@echo "+ brew bundle --file Brewfile"; brew bundle --file Brewfile 2>&1 | tee $(LOGS)/bootstrap.log
	$(MAKE) gen
	@echo "+ swift package resolve"; swift package --package-path clients/apple/packages/PlumbKit resolve 2>&1 | tee -a $(LOGS)/bootstrap.log
	$(MAKE) fixtures

gen: logs
	@echo "+ xcodegen generate --use-cache --spec clients/apple/project.yml"; PLUMB_PUBLIC_DOMAIN="$$(config/public-domain.sh)" xcodegen generate --use-cache --spec clients/apple/project.yml 2>&1 | tee $(LOGS)/gen.log

# No iPhone work until after v1.0 (PO 2026-11-26): test-ios is out of `make test` and every gate; run it by hand.
test: test-backend cross-backend test-entropy test-apple-pkg test-apple-demo test-mac

# Go backend (AM1 §4, §8). The toolchain comes from backend/go.mod's `toolchain` line; golangci-lint, gofumpt and
# govulncheck are `tool` directives there. cgo is hermetic: the system clang shim (it knows the macOS SDK) and
# none of the user's CGO_* flags (decisions/m0b-01-hermetic-go-env.md).
GO_ENV := env -u CGO_CFLAGS -u CGO_CPPFLAGS -u CGO_CXXFLAGS -u CGO_LDFLAGS GOTOOLCHAIN=auto \
          $(if $(filter Darwin,$(shell uname -s)),CC=/usr/bin/clang CXX=/usr/bin/clang++)
# Go runs one test binary per CPU by default; with several gates in their heavy slots that is dozens of test
# binaries at once (load 150-190 on 10 cores, 2026-11-26). GO_P caps packages built and tested in parallel per
# command (GOFLAGS -p); override with GO_P=10 on a quiet machine.
GO_P ?= 3
GO := $(GO_ENV) GOFLAGS=-p=$(GO_P) go -C backend
# Swift and Xcode builds start one compile job per core by default and saturate the machine (PO 2026-11-30).
# SWIFT_J caps compile jobs per command (swift -j, xcodebuild -jobs); SWIFT_NICE runs them at utility QoS, so they
# still use the whole CPU when the Mac is idle but give way to the person using it. On a quiet machine:
# SWIFT_J=10 SWIFT_NICE= make <target>. Every new swift or xcodebuild command uses these variables.
SWIFT_J ?= 4
SWIFT_NICE ?= taskpolicy -c utility
SWIFT_BUILD = $(SWIFT_NICE) swift build -j $(SWIFT_J)
SWIFT_TEST = $(SWIFT_NICE) swift test -j $(SWIFT_J)
SWIFT_RUN = $(SWIFT_NICE) swift run -j $(SWIFT_J)
XCODEBUILD = $(SWIFT_NICE) xcodebuild -jobs $(SWIFT_J)
# A hung `swift test` (seen twice under load, silent for ~1 h) fails after 15 min instead of holding the land lock.
# One Xcode build at a time across every worktree and plan (each one is ~4 GB and saturates the CPU). New targets that
# run xcodebuild must use it too.
XCODE_LOCK := lockf -k /tmp/plumb-xcode.lock
# UI test hang guards (a hang is a real failure; these are deadlines, not timing budgets). Per test: Xcode's own
# execution-time allowance (minute granularity) fails a stuck test and moves on. Per suite: a wall clock that starts
# once the Xcode lock is held; afterwards the app and runner this worktree launched are stopped, so nothing is left on
# screen or holding the lock while the PO is away. Override per run, e.g. UI_TEST_MAX=900 UI_SUITE_MAX=7200.
UI_TEST_ALLOW ?= 300
UI_TEST_MAX ?= 600
UI_SUITE_MAX ?= 5400
UI_TIMEOUTS = -test-timeouts-enabled YES -default-test-execution-time-allowance $(UI_TEST_ALLOW) -maximum-test-execution-time-allowance $(UI_TEST_MAX)
UI_GUARD = timeout -k 60 $(UI_SUITE_MAX)
UI_REAP = pkill -f '$(CURDIR)/$(DD)/Build/Products/Debug/(Plumb|PlumbMacUITests-Runner)\.app/' 2>/dev/null || true
# Heavy test commands (go test -race, swift test, swift build --build-tests, xcodebuild) are capped per command above
# (GO_P, SWIFT_J, SWIFT_NICE), not in how many run at once. An agent
# runs the make target through a machine-wide heavy slot, `swairm run --heavy -- make <target>`, so the swarm does
# not run dozens at once and load the machine to 100+.
# XCODE_LOCK is only for UI test runs (XCUITest drives the real screen, one at a time).
# Refuses to start a UI run while the UI hold is on or someone used the keyboard or mouse in the last 120 s
# (exit 3 / 4, one sentence); UI_FORCE=1 skips the idle check only (the lead). scripts/ui-screen.sh.
UI_MAY_RUN = scripts/ui-screen.sh may-run || exit $$?
SWIFT_TEST_TIMEOUT := $(shell command -v gtimeout >/dev/null 2>&1 && echo "gtimeout -k 30 900")
BACKEND_LOGS := $(CURDIR)/$(LOGS)
# Analyzers run through `go vet -vettool`: every backend/tools/analyzers/cmd/<name>/main.go is built and run by lint-backend.
BACKEND_VETTOOLS := $(notdir $(patsubst %/,%,$(dir $(wildcard backend/tools/analyzers/cmd/*/main.go))))
# Content hash of every tracked and untracked file under backend/ and of the generated Swift and TypeScript clients, so the staleness check works in a dirty worktree.
BACKEND_SNAPSHOT := git ls-files -z -co --exclude-standard -- backend clients/apple/packages/PlumbClient/Sources/PlumbClient/Generated clients/web/generated | xargs -0 shasum 2>/dev/null

# Race detector (PO 2026-11-26): task gates run WITHOUT -race (several times faster on a loaded machine); acceptance
# targets (accept-*) and `make test` keep it, and a test-pkg gate turns it on by itself when PKGS names a concurrency
# package (daemon, live updates, store, service kit, change source, infra). RACE=1 forces it anywhere.
RACE ?=
RACE_FLAG = $(if $(RACE),-race,)
RACE_PKGS_RE := internal/(daemon|service/live|service/kit|store|changesource|infra)
PKG_RACE_FLAG = $(if $(or $(RACE),$(shell printf '%s' '$(PKGS)' | grep -E '$(RACE_PKGS_RE)')),-race,)
test: RACE = 1

# Go stops a test binary after 10 min by default; the integration package (cold -race indexes of the M3b edge
# fixtures, ~4 min alone) runs past that when the swarm loads the machine. Generous per lessons rule 9.
GO_TEST_TIMEOUT ?= 30m

test-backend: logs
	@echo "+ (cd backend && go test $(RACE_FLAG) -timeout $(GO_TEST_TIMEOUT) ./...)"
	@$(GO) test $(RACE_FLAG) -timeout $(GO_TEST_TIMEOUT) ./... > $(BACKEND_LOGS)/test-backend.log 2>&1; status=$$?; \
	  grep -E "^(ok|FAIL|---|panic:)|error:|warning:|\.go:[0-9]+:" $(BACKEND_LOGS)/test-backend.log | grep -v 'duplicate -rpath' | head -40; \
	  if [ $$status != 0 ]; then echo "--- failures (full log: $(BACKEND_LOGS)/test-backend.log):"; \
	    grep -E "^(FAIL|--- FAIL|panic:)|running tests:" -A3 $(BACKEND_LOGS)/test-backend.log | head -30; fi; exit $$status

lint-backend: logs
	@echo "+ (cd backend && go generate ./...), then check that it changed nothing"
	@before="$$($(BACKEND_SNAPSHOT))"; \
	  $(GO) generate ./... > $(BACKEND_LOGS)/lint-backend-generate.log 2>&1 || { head -40 $(LOGS)/lint-backend-generate.log; exit 1; }; \
	  after="$$($(BACKEND_SNAPSHOT))"; \
	  if [ "$$before" != "$$after" ]; then echo "generated code is stale; commit what go generate wrote:"; \
	    diff <(echo "$$before") <(echo "$$after") | grep -E '^[<>]' | head -40; exit 1; fi
	@echo "+ (cd backend && go mod tidy -diff)"
	@$(GO) mod tidy -diff > $(BACKEND_LOGS)/lint-backend-tidy.log 2>&1 || { echo "go.mod/go.sum are not tidy:"; head -40 $(LOGS)/lint-backend-tidy.log; exit 1; }
	@echo "+ (cd backend && go tool golangci-lint run ./...)"
	@$(GO) tool golangci-lint run --allow-parallel-runners ./... > $(BACKEND_LOGS)/lint-backend-golangci.log 2>&1; status=$$?; \
	  head -40 $(LOGS)/lint-backend-golangci.log; exit $$status
	@echo "+ (cd backend && go tool gofumpt -l .)"
	@out="$$($(GO) tool gofumpt -l . 2>&1)"; status=$$?; \
	  if [ $$status -ne 0 ] || [ -n "$$out" ]; then echo "not gofumpt-formatted (cd backend && go tool gofumpt -w .):"; echo "$$out" | head -40; exit 1; fi
	@echo "+ (cd backend && go tool govulncheck ./...)"
	@$(GO) tool govulncheck ./... > $(BACKEND_LOGS)/lint-backend-vuln.log 2>&1; status=$$?; \
	  tail -n 20 $(LOGS)/lint-backend-vuln.log; exit $$status
	@for tool in $(BACKEND_VETTOOLS); do \
	  echo "+ (cd backend && go build -o ../.build/bin/$$tool ./tools/analyzers/cmd/$$tool && go vet -vettool=../.build/bin/$$tool ./...)"; \
	  { $(GO) build -o $(CURDIR)/.build/bin/$$tool ./tools/analyzers/cmd/$$tool && \
	    $(GO) vet -vettool=$(CURDIR)/.build/bin/$$tool ./...; } > $(BACKEND_LOGS)/lint-backend-$$tool.log 2>&1; status=$$?; \
	  head -40 $(LOGS)/lint-backend-$$tool.log; [ $$status -eq 0 ] || exit $$status; \
	done

# M2 acceptance (design/plans/M2-go-plan.md): the M2 scenarios, the column classification check and the store
# contract suites, with fixtures required (a missing fixture fails instead of skipping). Before the acceptance tests
# exist this reports no tests to run; a test directory that does not exist yet is named and left out.
ACCEPT_M2_RUN := ^(TestM2|TestColumnsClassified|TestContract)
ACCEPT_M2_DIRS := tests/invariant tests/integration internal/store
ACCEPT_M2_MISSING := $(strip $(foreach d,$(ACCEPT_M2_DIRS),$(if $(wildcard backend/$(d)),,$(d))))
ACCEPT_M2_PKGS := $(strip $(foreach d,$(ACCEPT_M2_DIRS),$(if $(wildcard backend/$(d)),./$(d)/...)))

accept-m2: logs
	@$(if $(ACCEPT_M2_MISSING),echo "accept-m2: not there yet (left out): $(ACCEPT_M2_MISSING)")
	@echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test -race -timeout $(GO_TEST_TIMEOUT) -count=1 -v -run '$(ACCEPT_M2_RUN)' $(ACCEPT_M2_PKGS))"
	@PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -timeout $(GO_TEST_TIMEOUT) -count=1 -v -run '$(ACCEPT_M2_RUN)' $(ACCEPT_M2_PKGS) \
	  > $(BACKEND_LOGS)/accept-m2.log 2>&1; status=$$?; \
	  grep -E "^(=== RUN|\s*--- (PASS|FAIL|SKIP)|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:" \
	    $(BACKEND_LOGS)/accept-m2.log | head -200; exit $$status

# M3b acceptance (design/plans/M3b-plan.md): the M3b scenarios (invariant #7, the history-rewrite scenarios) and the
# store contract suites, with fixtures required (a missing fixture fails instead of skipping). Before the acceptance
# tests exist this reports no tests to run; a test directory that does not exist yet is named and left out.
ACCEPT_M3B_RUN := ^(TestM3b|TestContract)
ACCEPT_M3B_DIRS := tests/invariant tests/integration internal/store internal/engines internal/indexer
ACCEPT_M3B_MISSING := $(strip $(foreach d,$(ACCEPT_M3B_DIRS),$(if $(wildcard backend/$(d)),,$(d))))
ACCEPT_M3B_PKGS := $(strip $(foreach d,$(ACCEPT_M3B_DIRS),$(if $(wildcard backend/$(d)),./$(d)/...)))

accept-m3b: logs
	@$(if $(ACCEPT_M3B_MISSING),echo "accept-m3b: not there yet (left out): $(ACCEPT_M3B_MISSING)")
	@echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test -race -timeout $(GO_TEST_TIMEOUT) -count=1 -v -run '$(ACCEPT_M3B_RUN)' $(ACCEPT_M3B_PKGS))"
	@PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -timeout $(GO_TEST_TIMEOUT) -count=1 -v -run '$(ACCEPT_M3B_RUN)' $(ACCEPT_M3B_PKGS) \
	  > $(BACKEND_LOGS)/accept-m3b.log 2>&1; status=$$?; \
	  grep -E "^(=== RUN|\s*--- (PASS|FAIL|SKIP)|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:" \
	    $(BACKEND_LOGS)/accept-m3b.log | head -200; exit $$status

# M4 acceptance (design/plans/M4-plan.md): the M4 scenarios, invariants #1, #8, #12 and #15 and the M4 store contract
# suites, with fixtures required (a missing fixture fails instead of skipping). The [A-Z] after the invariant number
# keeps TestInvariant1Rebuildable from matching TestInvariant11...; timing checks print WARN lines and pass. Before
# the acceptance tests exist this reports no tests to run; a test directory that does not exist yet is named and
# left out.
ACCEPT_M4_RUN := ^(TestM4|TestInvariant(1|8|12|15)[A-Z]|TestContract(GraphStore|FindingStore|ScoreStore|LedgerSnapshot))
ACCEPT_M4_DIRS := tests/invariant tests/integration tests/eval internal/store internal/engines internal/indexer
ACCEPT_M4_MISSING := $(strip $(foreach d,$(ACCEPT_M4_DIRS),$(if $(wildcard backend/$(d)),,$(d))))
ACCEPT_M4_PKGS := $(strip $(foreach d,$(ACCEPT_M4_DIRS),$(if $(wildcard backend/$(d)),./$(d)/...)))

accept-m4: logs
	@$(if $(ACCEPT_M4_MISSING),echo "accept-m4: not there yet (left out): $(ACCEPT_M4_MISSING)")
	@echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_M4_RUN)' $(ACCEPT_M4_PKGS))"
	@PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_M4_RUN)' $(ACCEPT_M4_PKGS) \
	  > $(BACKEND_LOGS)/accept-m4.log 2>&1; status=$$?; \
	  grep -E "^(=== RUN|\s*--- (PASS|FAIL|SKIP)|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:|WARN" \
	    $(BACKEND_LOGS)/accept-m4.log | head -200; exit $$status

# Light task gate (PO 2026-11-26: basic tests while building, full suites at milestone acceptance): tests only the Go
# packages this branch changed since it left master (merge-base), via test-pkg (so -race only for concurrency
# packages), and does nothing when no Go file changed. Whole suites (test-backend, make test) stay for acceptance.
test-changed: logs
	@base=$$(git merge-base HEAD master 2>/dev/null || echo master); \
	pkgs=$$(git diff --name-only "$$base" HEAD -- backend | grep '\.go$$' | xargs -n1 dirname 2>/dev/null | sort -u | sed 's#^backend/#./#' | while read d; do [ -d "backend/$${d#./}" ] && echo "$$d"; done | tr '\n' ' '); \
	if [ -z "$$pkgs" ]; then echo "test-changed: no Go packages changed since $$base"; exit 0; fi; \
	echo "test-changed: $$pkgs"; $(MAKE) --no-print-directory test-pkg PKGS="$$pkgs"

# M5 acceptance (design/plans/M5-plan.md): same shape as accept-m4. TestInvariant16/17 are anchored with [A-Z]; timing
# checks print WARN lines and pass. A directory that does not exist yet is named and left out.
ACCEPT_M5_RUN := ^(TestM5|TestInvariant(16|17)[A-Z]|TestContract(ClaimStore|DirectiveStore|SubsystemStore|DecisionStore|ViewStore))
ACCEPT_M5_DIRS := tests/invariant tests/integration tests/eval internal/store internal/engines internal/indexer internal/datadir internal/git/reposource
ACCEPT_M5_MISSING := $(strip $(foreach d,$(ACCEPT_M5_DIRS),$(if $(wildcard backend/$(d)),,$(d))))
ACCEPT_M5_PKGS := $(strip $(foreach d,$(ACCEPT_M5_DIRS),$(if $(wildcard backend/$(d)),./$(d)/...)))

accept-m5: logs
	@$(if $(ACCEPT_M5_MISSING),echo "accept-m5: not there yet (left out): $(ACCEPT_M5_MISSING)")
	@$(if $(strip $(foreach d,tests/eval tests/integration tests/invariant,$(if $(wildcard backend/$(d)),,$(d)))),echo "accept-m5: FAIL - required test directories missing: $(foreach d,tests/eval tests/integration tests/invariant,$(if $(wildcard backend/$(d)),,$(d)))"; exit 1)
	@echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_M5_RUN)' $(ACCEPT_M5_PKGS))"
	@PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_M5_RUN)' $(ACCEPT_M5_PKGS) \
	  > $(BACKEND_LOGS)/accept-m5.log 2>&1; status=$$?; \
	  grep -E "^(=== RUN|\s*--- (PASS|FAIL|SKIP)|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:|WARN" \
	    $(BACKEND_LOGS)/accept-m5.log | head -200; exit $$status

# The M5 timing tests: no -race (it distorts the numbers). They record PERF-WARNs (.build/perf-warnings.jsonl) and
# never fail on time; only a correctness failure fails.
perf-m5: logs
	@echo "+ (cd backend && go test -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestM5Perf' ./tests/integration/...)"
	@$(GO) test -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestM5Perf' ./tests/integration/... \
	  > $(BACKEND_LOGS)/perf-m5.log 2>&1; status=$$?; \
	  grep -E "^(\s*--- (PASS|FAIL|SKIP)|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:|WARN" \
	    $(BACKEND_LOGS)/perf-m5.log | head -100; exit $$status

# Package-scoped gate (design/plans/M4-plan.md speed rules): `make test-pkg PKGS='./internal/engines/refs/...
# ./internal/indexer/derive'`, paths relative to backend/. Runs -v so the WARN lines of passing tests reach the log;
# prints package results, failures, skips, compile errors and WARN lines, and on a failure the lines before each
# --- FAIL (where -v puts the test's messages).
test-pkg: logs
	@if [ -z "$(strip $(PKGS))" ]; then echo "usage: make test-pkg PKGS='./internal/<pkg>/... [...]' (paths relative to backend/)"; exit 2; fi
	@echo "+ (cd backend && go test $(PKG_RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v $(PKGS))"
	@$(GO) test $(PKG_RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v $(PKGS) > $(BACKEND_LOGS)/test-pkg.log 2>&1; status=$$?; \
	  grep -E "^(ok|FAIL|panic:)|^\s*--- (FAIL|SKIP)|error:|warning:|WARN|^[^[:space:]].*\.go:[0-9]+:" $(BACKEND_LOGS)/test-pkg.log \
	    | grep -v 'duplicate -rpath' | head -40; \
	  if [ $$status != 0 ]; then echo "--- failures (full log: $(BACKEND_LOGS)/test-pkg.log):"; \
	    grep -E -B8 "^\s*--- FAIL|^panic:" $(BACKEND_LOGS)/test-pkg.log | head -60; fi; exit $$status

# M3a content suite (design/plans/M3a-plan.md): the pure content packages and backend/tests/content, with fixtures
# required. Prints only package results, failures, skips and the acceptance/purity passes. A SKIP line fails the
# target: here a skipped test is a missing fixture or a missing extractor. Not part of `make test` (test-backend
# already runs these packages); test-content-nocgo is the CGO_ENABLED=0 run (heuristic extractor, V55).
CONTENT_PKGS := ./internal/markdown/... ./internal/adapters/... ./internal/source/... ./tests/content/...
CONTENT_SHOW := ^(ok|FAIL|panic:)|--- (FAIL|SKIP)|--- PASS: Test(Acceptance|ContentPurity)
# $(1) target name, $(2) extra environment, $(3) go test flags
define content_suite
	@echo "+ (cd backend && $(strip $(2) PLUMB_REQUIRE_FIXTURES=1) go test $(strip $(3) -timeout $(GO_TEST_TIMEOUT) -v) $(CONTENT_PKGS))"
	@( $(GO_ENV) $(2) PLUMB_REQUIRE_FIXTURES=1 go -C backend test $(3) -timeout $(GO_TEST_TIMEOUT) -v $(CONTENT_PKGS) ) \
	  > $(BACKEND_LOGS)/$(1).log 2>&1; status=$$?; \
	  grep -E '$(CONTENT_SHOW)' $(BACKEND_LOGS)/$(1).log | head -80; \
	  if [ $$status -ne 0 ]; then echo "$(1) failed: grep -E '\.go:[0-9]+:' $(LOGS)/$(1).log for the messages"; exit $$status; fi; \
	  if grep -qE -e '--- SKIP' $(BACKEND_LOGS)/$(1).log; then \
	    echo "$(1): skipped tests count as failures (run make fixtures); see $(LOGS)/$(1).log"; exit 1; fi
endef

test-content: logs
	$(call content_suite,test-content,,-race)

test-content-nocgo: logs
	$(call content_suite,test-content-nocgo,CGO_ENABLED=0,)

# AM1 §4.4: the backend builds without cgo for Linux and Windows on every land. `go vet` also type-checks the test
# files and the platform-specific files that the macOS lint never compiles.
CROSS_TARGETS := linux/amd64 linux/arm64 windows/amd64 windows/arm64

cross-backend: logs
	@: > $(LOGS)/cross-backend.log
	@for target in $(CROSS_TARGETS); do \
	  goos=$${target%/*}; goarch=$${target#*/}; \
	  echo "+ (cd backend && CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build ./... && go vet ./...)"; \
	  ( $(GO_ENV) CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch sh -c 'cd backend && go build ./... && go vet ./...' ) \
	    >> $(BACKEND_LOGS)/cross-backend.log 2>&1 || { head -40 $(LOGS)/cross-backend.log; exit 1; }; \
	done

# Swift packages (AM1 §7, V59): builds plumbd for the integration tests, then tests clients/apple/packages/PlumbClient (Swift 6
# mode, strict concurrency) with warnings as errors, then tests clients/apple/packages/PlumbKit with PLUMB_DEMO_PLUMBD and
# PLUMB_DEMO_DATA set (the plumbd built on the first line), so ReaderDemoIntegration runs instead of failing under
# PLUMB_REQUIRE_FIXTURES=1 (decisions/m6b-29-acceptance-report.md).
PLUMBD_BIN := $(CURDIR)/.build/bin/plumbd
# PlumbKit builds with Swift Build: the native build system copies .xcassets and .xcstrings uncompiled, so DS colours
# resolve to clear and String Catalog lookups fail under `swift test` (decisions/m6b-01-swiftbuild.md).
KIT_BUILD := --build-system swiftbuild
test-apple-pkg: logs
	@echo "+ (cd backend && go build -o $(PLUMBD_BIN) ./cmd/plumbd)"
	@$(GO) build -o $(PLUMBD_BIN) ./cmd/plumbd > $(LOGS)/test-apple-client.log 2>&1 || { head -40 $(LOGS)/test-apple-client.log; exit 1; }
	@echo "+ swift test --package-path clients/apple/packages/PlumbClient -Xswiftc -warnings-as-errors"
	@PLUMBD_BIN=$(PLUMBD_BIN) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --package-path clients/apple/packages/PlumbClient -Xswiftc -warnings-as-errors >> $(LOGS)/test-apple-client.log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Build complete" $(LOGS)/test-apple-client.log | head -40; exit $$status
	@echo "+ PLUMB_DEMO_PLUMBD=.build/bin/plumbd PLUMB_DEMO_DATA=fixtures-demo swift test --package-path clients/apple/packages/PlumbKit $(KIT_BUILD) --parallel"
	@PLUMB_DEMO_PLUMBD=$(PLUMBD_BIN) PLUMB_DEMO_DATA=$(DEMO_DATA) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --package-path clients/apple/packages/PlumbKit $(KIT_BUILD) --parallel >$(LOGS)/test-apple-kit.log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Build complete" $(LOGS)/test-apple-kit.log | grep -v "libtool: warning" | head -40; exit $$status
	$(call shell-test,test-apple-shell)

# Demo backend (M6a, AM1 S25): plumbd -mode demo serves the committed world in fixtures-demo/ so the Mac UI can be
# built and tested before the real engines exist. demo-data re-derives fixtures-demo/ from fixtures/entropy-small
# (make fixtures first); demo-check re-derives it without writing and fails if the committed files differ.
DEMO_DATA := $(CURDIR)/fixtures-demo
DEMO_DERIVE := $(GO) run ./internal/demo/world/cmd/derive-world -fixtures ../fixtures/entropy-small -out ../fixtures-demo

demo-bin: logs
	@echo "+ (cd backend && go build -o ../.build/bin/plumbd ./cmd/plumbd)"
	@$(GO) build -o $(PLUMBD_BIN) ./cmd/plumbd > $(LOGS)/demo-bin.log 2>&1 || { head -40 $(LOGS)/demo-bin.log; exit 1; }

demo: demo-bin
	@echo "+ .build/bin/plumbd -mode demo -demo-data fixtures-demo"
	@$(PLUMBD_BIN) -mode demo -demo-data $(DEMO_DATA)

demo-data: logs
	@echo "+ (cd backend && go run ./internal/demo/world/cmd/derive-world -fixtures ../fixtures/entropy-small -out ../fixtures-demo)"
	@$(DEMO_DERIVE) > $(LOGS)/demo-data.log 2>&1; status=$$?; tail -n 40 $(LOGS)/demo-data.log; exit $$status

demo-check: logs
	@if [ ! -d fixtures/entropy-small ] && [ "$${PLUMB_REQUIRE_FIXTURES:-}" != "1" ]; then \
	  echo "demo-check: skipped: fixtures/entropy-small is missing (run make fixtures; PLUMB_REQUIRE_FIXTURES=1 makes this an error)"; exit 0; fi; \
	echo "+ (cd backend && go run ./internal/demo/world/cmd/derive-world -fixtures ../fixtures/entropy-small -out ../fixtures-demo -check)"; \
	$(DEMO_DERIVE) -check > $(LOGS)/demo-check.log 2>&1; status=$$?; tail -n 40 $(LOGS)/demo-check.log; exit $$status

# The Mac shell package (M7a, decisions/m7a-01-layout-contract.md): PlumbShell's tests with PLUMB_DEMO_PLUMBD and
# PLUMB_DEMO_DATA set so its demo suites run against a real plumbd -mode demo. Built with Swift Build ($(KIT_BUILD)), which
# compiles DS.xcassets and every .xcstrings into the resource bundles, so DS colours resolve per appearance in snapshot
# tests and String(localized:) finds its tables (decisions/m7a2-01-shell-swiftbuild.md). Swift Build refuses
# -warnings-as-errors next to the third-party -suppress-warnings, so a `warning:` under clients/ in the build log fails
# the step instead (zero warnings in our code). $(1) is the log name.
SHELL_PKG := clients/apple/packages/PlumbShell
define shell-test
	@echo "+ swift build --build-tests --package-path $(SHELL_PKG) $(KIT_BUILD)"
	@$(SWIFT_TEST_TIMEOUT) $(SWIFT_BUILD) --build-tests --package-path $(SHELL_PKG) $(KIT_BUILD) > $(LOGS)/$(1).log 2>&1 \
	  || { grep -E "error:|warning:|failed" $(LOGS)/$(1).log | grep -v "libtool: warning" | head -40; exit 1; }
	@ours="$$(grep -E 'warning:' $(LOGS)/$(1).log | grep -E '/clients/' | grep -vE '\.build/|checkouts/' | sort -u)"; \
	  if [ -n "$$ours" ]; then echo "warnings in our code:"; echo "$$ours" | head -40; exit 1; fi
	@echo "+ PLUMB_DEMO_PLUMBD=.build/bin/plumbd PLUMB_DEMO_DATA=fixtures-demo swift test --skip-build --package-path $(SHELL_PKG) $(KIT_BUILD)"
	@PLUMB_DEMO_PLUMBD=$(PLUMBD_BIN) PLUMB_DEMO_DATA=$(DEMO_DATA) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --skip-build --package-path $(SHELL_PKG) $(KIT_BUILD) >> $(LOGS)/$(1).log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Build complete|skipped" $(LOGS)/$(1).log | grep -v "libtool: warning" | head -40; exit $$status
endef

test-shell: demo-bin
	$(call shell-test,test-shell)

# The Swift PlumbClient against plumbd -mode demo (Tests/PlumbClientTests/Demo, filter Demo).
test-apple-demo: demo-bin
	@echo "+ PLUMB_DEMO_PLUMBD=.build/bin/plumbd PLUMB_DEMO_DATA=fixtures-demo swift test --package-path clients/apple/packages/PlumbClient --filter Demo"
	@PLUMB_DEMO_PLUMBD=$(PLUMBD_BIN) PLUMB_DEMO_DATA=$(DEMO_DATA) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --package-path clients/apple/packages/PlumbClient -Xswiftc -warnings-as-errors --filter Demo \
	  > $(LOGS)/test-apple-demo.log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Executed|Build complete|No matching" $(LOGS)/test-apple-demo.log | head -40; exit $$status

# M6b reader against plumbd -mode demo (ReaderDemoIntegrationTests in PlumbRenderTests; skipped there with a reason when
# PLUMB_DEMO_PLUMBD is unset, failing with PLUMB_REQUIRE_FIXTURES=1).
test-reader-demo: demo-bin
	@echo "+ PLUMB_DEMO_PLUMBD=.build/bin/plumbd PLUMB_DEMO_DATA=fixtures-demo swift test --package-path clients/apple/packages/PlumbKit $(KIT_BUILD) --filter ReaderDemoIntegration"
	@PLUMB_DEMO_PLUMBD=$(PLUMBD_BIN) PLUMB_DEMO_DATA=$(DEMO_DATA) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --package-path clients/apple/packages/PlumbKit $(KIT_BUILD) --filter ReaderDemoIntegration \
	  > $(LOGS)/test-reader-demo.log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Executed|Build complete|No matching|skipped" $(LOGS)/test-reader-demo.log | grep -v "libtool: warning" | head -40; exit $$status

# Reader UI tests (M6b) against a live demo daemon: starts plumbd -mode demo with timer events and the manifest's clock,
# waits for its socket, runs the PlumbMacUITests classes Reader*, DesignGateTests and Golden* under the Xcode lock with
# TEST_RUNNER_PLUMB_SOCKET (the runner sees PLUMB_SOCKET), exports the attachments into design/Renders/m6/ (gitignored),
# stops plumbd and keeps the test exit status.
UI_READER_DATA := /tmp/plumb-$(WT_ID)
UI_READER_CLASSES = $(shell grep -rhoE 'class +(Reader[A-Za-z0-9_]*|DesignGateTests|Golden[A-Za-z0-9_]*) *:' clients/apple/uitests/MacUITests 2>/dev/null | sed -E 's/class +([A-Za-z0-9_]+).*/\1/' | sort -u)
DEMO_CLOCK = $(shell python3 -c 'import json; print(json.load(open("fixtures-demo/manifest.json"))["as_of"])')

ui-reader: gen demo-bin
	@$(UI_MAY_RUN); classes="$(UI_READER_CLASSES)"; \
	if [ -z "$$classes" ]; then echo "ui-reader: no Reader*, DesignGateTests or Golden* classes in clients/apple/uitests/MacUITests yet"; exit 1; fi; \
	sock="$(UI_READER_DATA)/run/plumb.sock"; rm -f "$$sock"; mkdir -p .build/results design/Renders/m6; rm -rf .build/results/ui-reader.xcresult; \
	echo "+ .build/bin/plumbd -mode demo -demo-data fixtures-demo -data $(UI_READER_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) &"; \
	$(PLUMBD_BIN) -mode demo -demo-data $(DEMO_DATA) -data $(UI_READER_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) > $(LOGS)/ui-reader-plumbd.log 2>&1 & pid=$$!; \
	reap() { $(UI_REAP); }; trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null; reap' EXIT; trap 'exit 143' TERM INT HUP; reap; \
	for i in $$(seq 1 300); do [ -S "$$sock" ] && break; kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
	if [ ! -S "$$sock" ]; then echo "ui-reader: plumbd did not open $$sock"; tail -n 20 $(LOGS)/ui-reader-plumbd.log; exit 1; fi; \
	only=""; for c in $$classes; do only="$$only -only-testing:PlumbMacUITests/$$c"; done; \
	echo "+ TEST_RUNNER_PLUMB_SOCKET=$$sock xcodebuild -scheme PlumbMacUITests -resultBundlePath .build/results/ui-reader.xcresult$$only test"; \
	TEST_RUNNER_PLUMB_SOCKET="$$sock" TEST_RUNNER_PLUMB_DATA_DIR="$(UI_READER_DATA)" $(XCODE_LOCK) $(UI_GUARD) $(XCODEBUILD) $(UI_TIMEOUTS) -project $(PROJECT) -scheme PlumbMacUITests -configuration Debug -destination 'platform=macOS,arch=arm64' \
	  -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- -resultBundlePath .build/results/ui-reader.xcresult $$only test 2>&1 | tee $(LOGS)/ui-reader.log | xcbeautify --quieter; status=$${PIPESTATUS[0]}; \
	$(UI_REAP); if [ $$status -eq 124 ] || [ $$status -eq 137 ]; then echo "ui-reader: HUNG: the suite passed UI_SUITE_MAX=$(UI_SUITE_MAX)s and was stopped"; fi; \
	if [ -d .build/results/ui-reader.xcresult ]; then \
	  echo "+ xcrun xcresulttool export attachments --path .build/results/ui-reader.xcresult --output-path design/Renders/m6"; \
	  xcrun xcresulttool export attachments --path .build/results/ui-reader.xcresult --output-path design/Renders/m6 > $(LOGS)/ui-reader-export.log 2>&1 \
	    || { tail -n 20 $(LOGS)/ui-reader-export.log; [ $$status -ne 0 ] || status=1; }; \
	fi; \
	exit $$status

# Today UI tests (M7a2) against a live demo daemon, the ui-reader pattern: starts plumbd -mode demo with timer events and
# the manifest's clock, waits for its socket, runs every `class Today…` of clients/apple/uitests/MacUITests/Today*.swift
# under the Xcode lock with TEST_RUNNER_PLUMB_SOCKET (the runner sees PLUMB_SOCKET), exports the attachments
# (screenshots) into design/Renders/m7a/ (gitignored), stops plumbd and keeps the test exit status.
UI_TODAY_DATA := /tmp/plumb-$(WT_ID)
UI_TODAY_CLASSES = $(shell cat clients/apple/uitests/MacUITests/Today*.swift 2>/dev/null | grep -oE 'class +Today[A-Za-z]*' | sed -E 's/class +//' | sort -u)

ui-today: gen demo-bin
	@$(UI_MAY_RUN); classes="$(UI_TODAY_CLASSES)"; \
	if [ -z "$$classes" ]; then echo "ui-today: no Today* classes in clients/apple/uitests/MacUITests/Today*.swift yet"; exit 1; fi; \
	sock="$(UI_TODAY_DATA)/run/plumb.sock"; rm -f "$$sock"; mkdir -p .build/results design/Renders/m7a; rm -rf .build/results/ui-today.xcresult; \
	echo "+ .build/bin/plumbd -mode demo -demo-data fixtures-demo -data $(UI_TODAY_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) &"; \
	$(PLUMBD_BIN) -mode demo -demo-data $(DEMO_DATA) -data $(UI_TODAY_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) > $(LOGS)/ui-today-plumbd.log 2>&1 & pid=$$!; \
	reap() { $(UI_REAP); }; trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null; reap' EXIT; trap 'exit 143' TERM INT HUP; reap; \
	for i in $$(seq 1 300); do [ -S "$$sock" ] && break; kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
	if [ ! -S "$$sock" ]; then echo "ui-today: plumbd did not open $$sock"; tail -n 20 $(LOGS)/ui-today-plumbd.log; exit 1; fi; \
	only=""; for c in $$classes; do only="$$only -only-testing:PlumbMacUITests/$$c"; done; \
	echo "+ TEST_RUNNER_PLUMB_SOCKET=$$sock xcodebuild -scheme PlumbMacUITests -resultBundlePath .build/results/ui-today.xcresult$$only test"; \
	TEST_RUNNER_PLUMB_SOCKET="$$sock" TEST_RUNNER_PLUMB_DATA_DIR="$(UI_TODAY_DATA)" $(XCODE_LOCK) $(UI_GUARD) $(XCODEBUILD) $(UI_TIMEOUTS) -project $(PROJECT) -scheme PlumbMacUITests -configuration Debug -destination 'platform=macOS,arch=arm64' \
	  -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- -resultBundlePath .build/results/ui-today.xcresult $$only test 2>&1 | tee $(LOGS)/ui-today.log | xcbeautify --quieter; status=$${PIPESTATUS[0]}; \
	$(UI_REAP); if [ $$status -eq 124 ] || [ $$status -eq 137 ]; then echo "ui-today: HUNG: the suite passed UI_SUITE_MAX=$(UI_SUITE_MAX)s and was stopped"; fi; \
	if [ -d .build/results/ui-today.xcresult ]; then \
	  echo "+ xcrun xcresulttool export attachments --path .build/results/ui-today.xcresult --output-path design/Renders/m7a"; \
	  xcrun xcresulttool export attachments --path .build/results/ui-today.xcresult --output-path design/Renders/m7a > $(LOGS)/ui-today-export.log 2>&1 \
	    || { tail -n 20 $(LOGS)/ui-today-export.log; [ $$status -ne 0 ] || status=1; }; \
	fi; \
	exit $$status

# PO preview of the reader window: try-app with the demo "Reader elements" document open in its own window
# (headings, lists, tasks, callouts, code, math, a diagram). Pass DOC=<d_ uid | path | plumb:// link> for another.
TRY_READER_DATA := /tmp/plumb-try-$(WT_ID)
TRY_READER_DOC := d_ecd22d444b33

try-reader:
	@$(MAKE) --no-print-directory try-app DOC="$(or $(DOC),$(TRY_READER_DOC))"

# PO preview of the REAL main window (sidebar, Today, menus, menu bar extra) against `plumbd -mode demo`: whatever has
# landed so far, nothing faked. Same flow as try-reader, with the UI tests' fixed clock; quit the app to stop the daemon.
try-app: gen demo-bin
	@echo "+ xcodebuild -scheme Plumb build (macOS, Debug, ad-hoc signed)"
	@$(XCODEBUILD) -project $(PROJECT) -scheme Plumb -configuration Debug -destination 'platform=macOS,arch=arm64' -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- build 2>&1 \
	  | tee $(LOGS)/try-app.log | xcbeautify --quieter
	@sock="$(TRY_READER_DATA)/run/plumb.sock"; rm -f "$$sock"; \
	echo "+ .build/bin/plumbd -mode demo -demo-data fixtures-demo -data $(TRY_READER_DATA) &"; \
	$(PLUMBD_BIN) -mode demo -demo-data $(DEMO_DATA) -data $(TRY_READER_DATA) > $(LOGS)/try-app-plumbd.log 2>&1 & pid=$$!; \
	trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null' EXIT; \
	for i in $$(seq 1 300); do [ -S "$$sock" ] && break; kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
	if [ ! -S "$$sock" ]; then echo "try-app: plumbd did not open $$sock"; tail -n 20 $(LOGS)/try-app-plumbd.log; exit 1; fi; \
	echo "+ open -W -n $(DD)/Build/Products/Debug/Plumb.app --args -PlumbSocket $$sock -PlumbFixedClock 2026-11-25T09:00:00Z $(if $(DOC),-PlumbOpenDoc $(DOC))"; \
	open -W -n $(DD)/Build/Products/Debug/Plumb.app --args -PlumbSocket "$$sock" -PlumbFixedClock 2026-11-25T09:00:00Z $(if $(DOC),-PlumbOpenDoc "$(DOC)")

# Real mode (MP, design/plans/MP-plan.md): plumbd -mode standalone serving a real repository from the real stores.
# try-real is the PO preview: the app against plumbd on a fresh copy of fixtures/entropy-small/telltale made under
# TRY_REAL_DATA/repo, with the data directory beside it in TRY_REAL_DATA/data (run make fixtures first); a REPO=
# gets its own data directory TRY_REAL_DATA/r-<hash of its path>/data, so each repository is the only one registered, or with REPO=<path> on that folder in place (plumbd only reads it; a REPO
# that contains the data directory is refused). The app runs on the real clock; quit it to stop plumbd.
# DOC=<repo-relative path | d_ uid | plumb:// link> also opens that document in the reader, e.g. DOC=README.md.
TRY_REAL_DATA := /tmp/plumb-try-real-$(WT_ID)
REAL_FIXTURE := $(CURDIR)/fixtures/entropy-small/telltale
# The PO's default real repository (PO 2026-11-26): the live telltale project when it exists on this Mac, read in
# place (plumbd only reads it). REPO=<path> picks another (e.g. REPO=~/www/carseatctrl); FIXTURE=1 uses the fixture copy.
TRY_REAL_REPO ?= $(wildcard $(HOME)/www/telltale)
TRY_REPO = $(if $(FIXTURE),,$(or $(REPO),$(TRY_REAL_REPO)))
# try-real indexes only the default branch (PO 2026-11-27): no worktrees, no other branches, no pins, set through
# plumbd's -setting flags (the flag layer of the service settings; Settings shows them locked). ALL_SNAPSHOTS=1 drops
# the flags, so the normal default policy (recently active worktrees and branches) applies.
TRY_REAL_POLICY = $(if $(ALL_SNAPSHOTS),,-setting index.worktrees=none -setting index.branches=default -setting index.pinned=)

# try-real builds without XCODE_LOCK: it is the PO's own build (main checkout DerivedData), so it skips the agents' queue.
try-real: gen demo-bin
	@if [ -n "$(TRY_REPO)" ]; then \
	  repo="$$(cd "$(TRY_REPO)" 2>/dev/null && pwd -P)" || { echo "try-real: REPO=$(TRY_REPO) is not a folder"; exit 1; }; \
	  mkdir -p "$(TRY_REAL_DATA)" && dreal="$$(cd "$(TRY_REAL_DATA)" && pwd -P)" || exit 1; \
	  case "$$dreal/" in "$$repo"/*) echo "try-real: REPO=$$repo contains the data directory $$dreal: plumbd never writes under a repository"; exit 1;; esac; \
	  tdata="$(TRY_REAL_DATA)/r-$$(printf %s "$$repo" | shasum | cut -c1-12)"; \
	else \
	  if [ ! -d "$(REAL_FIXTURE)" ]; then echo "try-real: $(REAL_FIXTURE) is missing: run make fixtures"; exit 1; fi; \
	  rm -rf "$(TRY_REAL_DATA)" && mkdir -p "$(TRY_REAL_DATA)" && cp -Rp "$(REAL_FIXTURE)" "$(TRY_REAL_DATA)/repo" || exit 1; \
	  repo="$(TRY_REAL_DATA)/repo"; tdata="$(TRY_REAL_DATA)"; \
	fi; \
	echo "+ xcodebuild -scheme Plumb build (macOS, Debug, ad-hoc signed)"; \
	$(XCODEBUILD) -project $(PROJECT) -scheme Plumb -configuration Debug -destination 'platform=macOS,arch=arm64' -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- build 2>&1 \
	  | tee $(LOGS)/try-real.log | xcbeautify --quieter; [ $${PIPESTATUS[0]} -eq 0 ] || exit 1; \
	sock="$$tdata/data/run/plumb.sock"; mkdir -p "$$tdata/data"; rm -f "$$sock"; \
	echo "+ .build/bin/plumbd -mode standalone -data $$tdata/data -repo $$repo $(TRY_REAL_POLICY) &"; \
	echo "try-real: $(if $(ALL_SNAPSHOTS),indexing with the normal snapshot policy,indexing the default branch only (ALL_SNAPSHOTS=1 for every recent branch and worktree))"; \
	$(PLUMBD_BIN) -mode standalone -data "$$tdata/data" -repo "$$repo" $(TRY_REAL_POLICY) > $(LOGS)/try-real-plumbd.log 2>&1 & pid=$$!; \
	trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null' EXIT; \
	for i in $$(seq 1 300); do [ -S "$$sock" ] && break; kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
	if [ ! -S "$$sock" ]; then echo "try-real: plumbd did not open $$sock"; tail -n 20 $(LOGS)/try-real-plumbd.log; exit 1; fi; \
	echo "+ open -W -n $(DD)/Build/Products/Debug/Plumb.app --args -PlumbSocket $$sock$(if $(DOC), -PlumbOpenDoc $(DOC))"; \
	open -W -n $(DD)/Build/Products/Debug/Plumb.app --args -PlumbSocket "$$sock" $(if $(DOC),-PlumbOpenDoc "$(DOC)")

# The real-mode Go suites (TestReal*, TestMP*), with the test-pkg filter. A package directory that does not exist yet
# is named and left out; with no matching tests yet this passes.
REAL_RUN := ^(TestReal|TestMP)
REAL_DIRS := tests/conformance tests/invariant internal/service internal/daemon cmd/plumbd
REAL_MISSING := $(strip $(foreach d,$(REAL_DIRS),$(if $(wildcard backend/$(d)),,$(d))))
REAL_PKGS := $(strip $(foreach d,$(REAL_DIRS),$(if $(wildcard backend/$(d)),./$(d)/...)))

test-real: logs
	@$(if $(REAL_MISSING),echo "test-real: not there yet (left out): $(REAL_MISSING)")
	@echo "+ (cd backend && go test $(RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(REAL_RUN)' $(REAL_PKGS))"
	@$(GO) test $(RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(REAL_RUN)' $(REAL_PKGS) > $(BACKEND_LOGS)/test-real.log 2>&1; status=$$?; \
	  grep -E "^(ok|FAIL|panic:)|^\s*--- (FAIL|SKIP)|error:|warning:|WARN|^[^[:space:]].*\.go:[0-9]+:" $(BACKEND_LOGS)/test-real.log \
	    | grep -v 'duplicate -rpath' | head -40; \
	  if [ $$status != 0 ]; then echo "--- failures (full log: $(BACKEND_LOGS)/test-real.log):"; \
	    grep -E -B8 "^\s*--- FAIL|^panic:" $(BACKEND_LOGS)/test-real.log | head -60; fi; exit $$status

# PlumbShell's Real suites against plumbd -mode standalone on fixtures/entropy-small/telltale (the tests copy it).
# Until a Real test exists this says so and passes.
test-shell-real: demo-bin
	@if ! grep -rqE '(func|struct|class) +[A-Za-z0-9_]*Real' $(SHELL_PKG)/Tests 2>/dev/null; then echo "test-shell-real: no Real tests yet"; exit 0; fi; \
	echo "+ swift build --build-tests --package-path $(SHELL_PKG) $(KIT_BUILD)"; \
	$(SWIFT_TEST_TIMEOUT) $(SWIFT_BUILD) --build-tests --package-path $(SHELL_PKG) $(KIT_BUILD) > $(LOGS)/test-shell-real.log 2>&1 \
	  || { grep -E "error:|warning:|failed" $(LOGS)/test-shell-real.log | grep -v "libtool: warning" | head -40; exit 1; }; \
	ours="$$(grep -E 'warning:' $(LOGS)/test-shell-real.log | grep -E '/clients/' | grep -vE '\.build/|checkouts/' | sort -u)"; \
	if [ -n "$$ours" ]; then echo "warnings in our code:"; echo "$$ours" | head -40; exit 1; fi; \
	echo "+ PLUMB_REAL_PLUMBD=.build/bin/plumbd PLUMB_REAL_FIXTURE=fixtures/entropy-small/telltale swift test --skip-build --package-path $(SHELL_PKG) $(KIT_BUILD) --filter Real"; \
	PLUMB_REAL_PLUMBD=$(PLUMBD_BIN) PLUMB_REAL_FIXTURE=$(REAL_FIXTURE) $(SWIFT_TEST_TIMEOUT) $(SWIFT_TEST) --skip-build --package-path $(SHELL_PKG) $(KIT_BUILD) --filter Real \
	  >> $(LOGS)/test-shell-real.log 2>&1; status=$$?; \
	if grep -q "No matching test cases" $(LOGS)/test-shell-real.log; then echo "test-shell-real: no Real tests yet"; exit 0; fi; \
	grep -E "error:|warning:|✘|Test run|Build complete|skipped" $(LOGS)/test-shell-real.log | grep -v "libtool: warning" | head -40; exit $$status

# MP acceptance (design/plans/MP-plan.md): test-real with fixtures required, the ledger JudgmentStore contract suite, and
# the demo suites (demo mode unchanged). One log; prints results, failures, skips and WARN lines; stops at the first
# failing step.
ACCEPT_MP_DEMO_RUN := ^(TestDemo|TestTranscripts)

accept-mp: logs
	@$(if $(REAL_MISSING),echo "accept-mp: not there yet (left out): $(REAL_MISSING)")
	@: > $(BACKEND_LOGS)/accept-mp.log; \
	echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(REAL_RUN)' $(REAL_PKGS))"; \
	PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(REAL_RUN)' $(REAL_PKGS) >> $(BACKEND_LOGS)/accept-mp.log 2>&1; status=$$?; \
	if [ $$status -eq 0 ]; then \
	  echo "+ (cd backend && go test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestContractJudgmentStore$$' ./internal/store/...)"; \
	  PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestContractJudgmentStore$$' ./internal/store/... >> $(BACKEND_LOGS)/accept-mp.log 2>&1; status=$$?; \
	fi; \
	if [ $$status -eq 0 ]; then \
	  echo "+ (cd backend && go test -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_MP_DEMO_RUN)' ./internal/demo/... ./tests/conformance/...)"; \
	  $(GO) test -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '$(ACCEPT_MP_DEMO_RUN)' ./internal/demo/... ./tests/conformance/... >> $(BACKEND_LOGS)/accept-mp.log 2>&1; status=$$?; \
	fi; \
	grep -E "^(ok|FAIL|panic:)|^\s*--- (FAIL|SKIP)|no tests to run|matched no packages|WARN" $(BACKEND_LOGS)/accept-mp.log; \
	grep -cE "^\s*--- PASS" $(BACKEND_LOGS)/accept-mp.log | sed 's/^/accept-mp: passed tests: /'; \
	if [ $$status -ne 0 ]; then echo "--- failure context (log: $(BACKEND_LOGS)/accept-mp.log) ---"; \
	  grep -E -B8 "^\s*--- FAIL|^panic:" $(BACKEND_LOGS)/accept-mp.log | head -60; fi; \
	exit $$status

test-mac: gen
	@echo "+ xcodebuild -scheme Plumb build test (macOS, ad-hoc signed, Debug entitlements)"
	@$(XCODEBUILD) -project $(PROJECT) -scheme Plumb -configuration Debug -destination 'platform=macOS,arch=arm64' -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- build test 2>&1 | tee $(LOGS)/test-mac.log | xcbeautify --quieter

test-ios: gen
	@echo "+ xcodebuild -scheme PlumbCompanion test (pinned simulator)"
	@$(XCODE_LOCK) $(XCODEBUILD) -project $(PROJECT) -scheme PlumbCompanion -destination "platform=iOS Simulator,id=$$(scripts/sim-id.sh iphone)" -derivedDataPath $(DD) $(IOS_SIGNING) test 2>&1 | tee $(LOGS)/test-ios.log | xcbeautify --quieter

# Mac UI tests drive the real pointer, so they run under a machine-wide lock. Like ui-reader: a demo plumbd for this
# worktree (fixed clock, timer events), its socket and data folder handed to the runner (TEST_RUNNER_PLUMB_SOCKET /
# TEST_RUNNER_PLUMB_DATA_DIR; UITestApp refuses to launch without them, so the app never reaches the installed daemon),
# then the attachments exported into design/Renders/ui/ (gitignored). SUITE=<class> (or <class>/<test>, or several separated by spaces: one build, one run) narrows the run.
# The Debug app is app.plumb.mac.dev, never the installed app.plumb.mac (decisions/uit-01-debug-bundle-id.md).
UI_DATA := /tmp/plumb-$(WT_ID)-ui
UI_RENDERS ?= design/Renders/ui
ui: gen demo-bin
	@$(UI_MAY_RUN); sock="$(UI_DATA)/run/plumb.sock"; rm -f "$$sock"; mkdir -p .build/results $(UI_RENDERS); rm -r -f .build/results/ui.xcresult; \
	echo "+ .build/bin/plumbd -mode demo -demo-data fixtures-demo -data $(UI_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) &"; \
	$(PLUMBD_BIN) -mode demo -demo-data $(DEMO_DATA) -data $(UI_DATA) -demo-events 200ms -demo-clock $(DEMO_CLOCK) > $(LOGS)/ui-plumbd.log 2>&1 & pid=$$!; \
	reap() { $(UI_REAP); }; trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null; reap' EXIT; trap 'exit 143' TERM INT HUP; reap; \
	for i in $$(seq 1 300); do [ -S "$$sock" ] && break; kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
	if [ ! -S "$$sock" ]; then echo "ui: plumbd did not open $$sock"; tail -n 20 $(LOGS)/ui-plumbd.log; exit 1; fi; \
	echo "+ TEST_RUNNER_PLUMB_SOCKET=$$sock xcodebuild -scheme PlumbMacUITests -resultBundlePath .build/results/ui.xcresult $(foreach s,$(SUITE),-only-testing:PlumbMacUITests/$(s)) test"; \
	TEST_RUNNER_PLUMB_SOCKET="$$sock" TEST_RUNNER_PLUMB_DATA_DIR="$(UI_DATA)" $(XCODE_LOCK) $(UI_GUARD) $(XCODEBUILD) $(UI_TIMEOUTS) -project $(PROJECT) -scheme PlumbMacUITests -configuration Debug -destination 'platform=macOS,arch=arm64' \
	  -derivedDataPath $(DD) CODE_SIGN_IDENTITY=- -resultBundlePath .build/results/ui.xcresult $(foreach s,$(SUITE),-only-testing:PlumbMacUITests/$(s)) test 2>&1 | tee $(LOGS)/ui.log | xcbeautify --quieter; status=$${PIPESTATUS[0]}; \
	$(UI_REAP); if [ $$status -eq 124 ] || [ $$status -eq 137 ]; then echo "ui: HUNG: the suite passed UI_SUITE_MAX=$(UI_SUITE_MAX)s and was stopped"; fi; \
	if [ -d .build/results/ui.xcresult ]; then \
	  echo "+ xcrun xcresulttool export attachments --path .build/results/ui.xcresult --output-path $(UI_RENDERS)"; \
	  xcrun xcresulttool export attachments --path .build/results/ui.xcresult --output-path $(UI_RENDERS) > $(LOGS)/ui-export.log 2>&1 \
	    && python3 scripts/ui-renders-name.py $(UI_RENDERS) \
	    || { tail -n 20 $(LOGS)/ui-export.log; [ $$status -ne 0 ] || status=1; }; \
	fi; \
	exit $$status

ui-ios: gen
	@echo "+ xcodebuild -scheme PlumbCompanionUITests test"
	@$(XCODE_LOCK) $(XCODEBUILD) -project $(PROJECT) -scheme PlumbCompanionUITests -destination "platform=iOS Simulator,id=$$(scripts/sim-id.sh iphone)" -derivedDataPath $(DD) $(IOS_SIGNING) $(if $(SUITE),-only-testing:PlumbCompanionUITests/$(SUITE)) test 2>&1 | tee $(LOGS)/ui-ios.log | xcbeautify --quieter

# M1 profiles (APP_DESIGN §15.4): each lands in fixtures/entropy-<profile>, and its tree hash is printed at the end.
ENTROPY_PROFILES := small edge refusals injection secrets
ENTROPY := $(SWIFT_RUN) --skip-build --package-path tools/entropy entropy

fixtures: logs
	@echo "+ swift build --package-path tools/entropy"
	@$(SWIFT_BUILD) --package-path tools/entropy > $(LOGS)/fixtures-build.log 2>&1; status=$$?; \
	  grep -E "error:|warning:" $(LOGS)/fixtures-build.log | head -40; exit $$status
	@echo "+ swift run --package-path tools/entropy entropy --seed 42 --profile small --out fixtures/entropy-small"
	@$(ENTROPY) --seed 42 --profile small --out fixtures/entropy-small > $(LOGS)/fixtures.log 2>&1; status=$$?; \
	  tail -n 40 $(LOGS)/fixtures.log; [ $$status -eq 0 ] || exit $$status
	@for profile in $(filter-out small,$(ENTROPY_PROFILES)); do \
	  echo "+ swift run --package-path tools/entropy entropy --seed 42 --profile $$profile --out fixtures/entropy-$$profile"; \
	  $(ENTROPY) --seed 42 --profile $$profile --out fixtures/entropy-$$profile > $(LOGS)/fixtures-$$profile.log 2>&1; status=$$?; \
	  cat $(LOGS)/fixtures-$$profile.log >> $(LOGS)/fixtures.log; tail -n 40 $(LOGS)/fixtures-$$profile.log; \
	  [ $$status -eq 0 ] || exit $$status; \
	done
	@for profile in $(ENTROPY_PROFILES); do \
	  hash="$$($(ENTROPY) hash fixtures/entropy-$$profile)" || exit 1; echo "$$hash  fixtures/entropy-$$profile"; \
	done

fixtures-check:
	@scripts/fixtures-check.sh

test-entropy: logs
	@echo "+ swift test --package-path tools/entropy"
	@$(SWIFT_TEST) --package-path tools/entropy > $(LOGS)/test-entropy.log 2>&1; status=$$?; \
	  grep -E "error:|warning:|✘|Test run|Build complete" $(LOGS)/test-entropy.log | head -40; exit $$status

# The deterministic eval suites (M4 and M5) and the AI replay suite (M9, APP_DESIGN 11.12): every v1 task's recorded
# output replays through the router and the evidence validator; a prompt or schema change without re-recorded outputs
# fails. Re-record: (cd backend && go test ./tests/ai -run TestAIEvalReplay -update).
eval-replay: logs
	@echo "+ (cd backend && go test -count=1 -run '^(TestM4Eval|TestM5Eval|TestAIEval|TestAIWorker)' ./tests/eval/... ./tests/ai/...)"
	@$(GO) test -count=1 -timeout $(GO_TEST_TIMEOUT) -run '^(TestM4Eval|TestM5Eval|TestAIEval|TestAIWorker)' ./tests/eval/... ./tests/ai/... \
	  > $(BACKEND_LOGS)/eval-replay.log 2>&1; status=$$?; \
	  grep -E "^(\s*--- FAIL|PASS|FAIL|ok|panic:)|no tests to run|matched no packages|\.go:[0-9]+:|WARN" \
	    $(BACKEND_LOGS)/eval-replay.log | head -100; exit $$status

eval-device:
	@echo "eval-device: needs a Mac with Apple Intelligence (M9)"

# Boots out this worktree's plumbd LaunchAgent (label app.plumb.plumbd.$(WT_ID)); "not found" is fine.
daemon-stop:
	@scripts/daemon-stop.sh

spike-hook:
	@scripts/spike-hook-go.sh

lint: lint-backend lint-shell lint-apple

# Apple lint (M6b): token lint, stubs, DesignLint, swiftformat over clients/apple (never build products or generated
# code), String Catalog completeness, and the zero-warnings check over .build/logs.
SWIFTFORMAT_EXCLUDE := clients/apple/packages/*/.build,clients/apple/packages/PlumbClient/Sources/PlumbClient/Generated,clients/apple/Plumb.xcodeproj
lint-apple: logs
	scripts/lint-tokens.sh
	scripts/lint-stubs.sh
	@echo "+ designlint"; swift run --package-path tools/designlint designlint
	@echo "+ swiftformat clients/apple --lint"; swiftformat clients/apple --exclude '$(SWIFTFORMAT_EXCLUDE)' --lint --lenient 2>&1 | tail -20; test $${PIPESTATUS[0]} -eq 0
	scripts/check-catalogs.py
	scripts/check-warnings.sh

# PlumbShell and the Mac app's shell sources (M7a): format, placeholders, catalogs, DesignLint. The mac folders are
# linted once they exist (m7a-15 adds MenuBar/ and Features/Shell/).
SHELL_FORMAT_PATHS := $(SHELL_PKG)/Package.swift $(SHELL_PKG)/Sources $(SHELL_PKG)/Tests \
  $(wildcard clients/apple/mac/Sources/Scenes clients/apple/mac/Sources/MenuBar clients/apple/mac/Sources/Features/Shell)
lint-shell: logs
	@echo "+ swiftformat --lint --lenient $(SHELL_FORMAT_PATHS)"
	@swiftformat $(SHELL_FORMAT_PATHS) --lint --lenient 2>&1 | tail -20; test $${PIPESTATUS[0]} -eq 0
	scripts/lint-stubs.sh
	scripts/check-catalogs.py
	@echo "+ swift run --package-path tools/designlint designlint $(SHELL_PKG)/Sources clients/apple/mac/Sources"
	@$(SWIFT_RUN) --package-path tools/designlint designlint $(SHELL_PKG)/Sources clients/apple/mac/Sources > $(LOGS)/lint-shell-designlint.log 2>&1; status=$$?; \
	  grep -E "^designlint:|error:|: literal" $(LOGS)/lint-shell-designlint.log | tail -20; exit $$status

# The standing indexing benchmark (ix-05; tools/bench/README.md). Warn-only: timing never fails it. It runs as a
# background job inside a heavy slot and waits up to 9 min per call: on RUNNING run `make bench-index-wait` again.
# BENCH_LARGE=<path to a full clone> adds the large-repository run; the other knobs are in tools/bench/index-bench.sh.
bench-index:
	@echo "+ job bench-index: tools/bench/index-bench.sh (heavy slot)"
	@swairm run --bg --heavy --name bench-index -- tools/bench/index-bench.sh
	@$(MAKE) --no-print-directory bench-index-wait
bench-index-dry:
	@echo "+ job bench-index-dry: BENCH_MODE=dry tools/bench/index-bench.sh (heavy slot)"
	@swairm run --bg --heavy --name bench-index-dry -- BENCH_MODE=dry tools/bench/index-bench.sh
	@$(MAKE) --no-print-directory bench-index-wait BENCH_JOB=bench-index-dry
BENCH_JOB ?= bench-index
bench-index-wait:
	@out=$$(swairm wait --for 9 job:$(BENCH_JOB)); s=$$?; echo "$$out"; \
	  case "$$out" in RUNNING*) echo "bench: still running; make $(if $(filter bench-index-dry,$(BENCH_JOB)),bench-index-wait BENCH_JOB=bench-index-dry,bench-index-wait)";; esac; exit $$s

perf:
	@echo "perf: performance tests arrive with the large profile (M12)"

release:
	@scripts/release.sh

release-check:
	@scripts/release.sh --check

# Humans only (BUILD_PROMPT §3, §6). Agents must never run this.
approve-golden:
	@echo "approve-golden is for humans only"; exit 1

# Removes build products and the generated project and fixtures; never touches ~/Library/Application Support/Plumb.
clean:
	rm -rf .build clients/apple/Plumb.xcodeproj fixtures
	-@xcrun simctl list devices -j | python3 -c 'import json,sys; [print(d["udid"]) for ds in json.load(sys.stdin)["devices"].values() for d in ds if d["name"].startswith("Plumb-$(WT_ID) ")]' | xargs -I{} xcrun simctl delete {}

# M8a: the MCP bridge (design/plans/M8a-plan.md, APP_DESIGN 12.2).
#
# plumb-bin builds plumbd and plumb into .build/bin. test-mcp runs the golden MCP transcripts through the built plumb
# binary against plumbd -mode standalone on a sandbox copy of entropy-small/telltale (backend/tests/mcp; regenerate a
# transcript only by hand: go test ./tests/mcp -run <name> -update, after reading the diff). accept-m8a adds the live
# check on a FRESH CLONE of this repository's main checkout (TestLiveDogfood) and prints its key lines.
plumb-bin: logs
	@echo "+ (cd backend && go build -o ../.build/bin/ ./cmd/plumbd ./cmd/plumb)"
	@$(GO) build -o $(CURDIR)/.build/bin/ ./cmd/plumbd ./cmd/plumb > $(LOGS)/plumb-bin.log 2>&1 || { grep -v 'duplicate -rpath' $(LOGS)/plumb-bin.log | head -40; exit 1; }

test-mcp: logs
	@echo "+ (cd backend && PLUMB_REQUIRE_FIXTURES=1 go test $(RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestMCP' ./tests/mcp)"
	@PLUMB_REQUIRE_FIXTURES=1 $(GO) test $(RACE_FLAG) -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestMCP' ./tests/mcp > $(BACKEND_LOGS)/test-mcp.log 2>&1; status=$$?; \
	  grep -E "^(ok|FAIL|panic:)|^\s*--- (PASS|FAIL|SKIP)|error:|warning:|WARN|^[^[:space:]].*\.go:[0-9]+:" $(BACKEND_LOGS)/test-mcp.log \
	    | grep -v 'duplicate -rpath' | head -60; \
	  if [ $$status != 0 ]; then echo "--- failures (full log: $(BACKEND_LOGS)/test-mcp.log):"; \
	    grep -E -B8 "^\s*--- FAIL|^panic:" $(BACKEND_LOGS)/test-mcp.log | head -60; fi; exit $$status

accept-m8a: test-mcp
	@echo "+ (cd backend && PLUMB_LIVE_CLONE=1 go test -race -count=1 -v -run '^TestLiveDogfood$$' ./tests/mcp)"
	@PLUMB_LIVE_CLONE=1 PLUMB_REQUIRE_FIXTURES=1 $(GO) test -race -count=1 -timeout $(GO_TEST_TIMEOUT) -v -run '^TestLiveDogfood$$' ./tests/mcp > $(BACKEND_LOGS)/accept-m8a.log 2>&1; status=$$?; \
	  grep -E "LIVE |PERF-WARN|^\s*--- (PASS|FAIL|SKIP)|^(ok|FAIL|panic:)|\.go:[0-9]+:" $(BACKEND_LOGS)/accept-m8a.log | grep -v 'duplicate -rpath' | head -40; \
	  if [ $$status != 0 ]; then echo "--- failures (full log: $(BACKEND_LOGS)/accept-m8a.log):"; \
	    grep -E -B8 "^\s*--- FAIL|^panic:" $(BACKEND_LOGS)/accept-m8a.log | head -60; fi; exit $$status

# Record the running app with Instruments while you use it; prints a short summary to paste to the lead.
perf-record:
	@bash tools/perf/record.sh

# make install: puts Plumb on this Mac the way a user gets it, built from this checkout. Builds Plumb.app in Release
# (the real LaunchAgent label and data folder, ~/Library/Application Support/Plumb) with plumbd, plumb and plumb-hook
# built from backend/ into Contents/Helpers, then runs the user installer, scripts/install.sh: the app goes into
# /Applications, opens and starts plumbd, the command line is linked into ~/.local/bin and Claude Code (and Codex)
# get the plumb MCP server at user scope. Signed ad hoc with the Debug entitlements file (no iCloud or push), since
# the Release entitlements need a provisioning profile; the app reads its own entitlements and turns the cloud
# mirror off. REPO=<folder> (space-separated for several) also adds folders to Plumb. The PLUMB_DATA_DIR this
# Makefile exports (a dev data folder) doesn't reach the install: scripts/install.sh unsets it and PLUMB_SOCKET, so its
# doctor check and --add talk to the app's real helper (before that, make install waited and reopened Plumb forever).
INSTALL_DD := .build/dd-install
install: gen logs
	@echo "+ xcodebuild -scheme Plumb -configuration Release build (ad hoc signed, no iCloud entitlements)"
	@$(XCODEBUILD) -project $(PROJECT) -scheme Plumb -configuration Release -destination 'platform=macOS,arch=arm64' \
	  -derivedDataPath $(INSTALL_DD) CODE_SIGN_IDENTITY=- CODE_SIGN_ENTITLEMENTS=$(CURDIR)/clients/apple/Config/Plumb-Debug.entitlements build 2>&1 \
	  | tee $(LOGS)/install.log | xcbeautify --quieter
	@scripts/install.sh --app $(INSTALL_DD)/Build/Products/Release/Plumb.app $(foreach r,$(REPO),--add $(r))

# make uninstall: removes what make install set up (scripts/uninstall.sh): Claude Code hooks and MCP entry, Codex,
# the ~/.local/bin links, the helper and Plumb.app (to the Trash). Keeps ~/Library/Application Support/Plumb unless
# DELETE_DATA=1. Asks first.
uninstall:
	@scripts/uninstall.sh $(if $(DELETE_DATA),--delete-data)
