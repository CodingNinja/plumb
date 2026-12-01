# M89 plan: notes and acceptance

M8 core (CLI, MCP 13+3 tools, hooks, receipts, proposals) + M9 on-device AI (FoundationModels, six v1 tasks) + four data gaps

Kept from the milestone's plan file when the tickets moved into swairm on 2026-11-29. The tickets are no longer in this repository: `swairm ticket list --milestone M89 --all` lists them. The text below is the plan's own, unchanged, so it may name commands and files of the old agent kit.

## Notes

1. Lead: session markdown-doc-app-dd, 2026-11-27. Integration branch m89/integration (worktree .worktrees/m89-integration); lead lands on master with ~/plumb-scratch/m89-merge.sh under .git/agent-land.lock. Builders never land or merge.
2. AM1 (design/amendments/AM1-go-core.md) overrides APP_DESIGN.md: Go core plumbd, plumb.v1 JSON-RPC, Swift apps are clients. AI per AM1 §5.7: plumbd owns the AI job queue; the Mac app registers as the FoundationModels worker while it runs; per-repo on-device-only rule enforced by the daemon.
3. Read ONLY cited ranges (grep -n then sed -n, at most 400 lines at a time). design/APP_DESIGN.md: §11 = lines 4805-5257, §12.2 = 5267-5357, §12.5-12.10 = 5437-5600, M9 row = line 5862, scope table line 341. design/plans/agents-m8.md (stage 1/2 list) and design/plans/M8a-notes.md (what exists). handoffs/lead-handover-2026-11-27e.md item 8 (data gaps).
4. Protocol: edit protocol/plumb.v1, then cd backend && go generate ./internal/protocol/gen/ (writes Go, PlumbClient Swift, clients/web/generated/plumb.v1.ts; commit all). Other leads also add methods (session -0b: rules catalogue; -ea: qa-12 app Add Repository). On conflicts keep both sides and regenerate. Bump openrpc info.version minor for additive changes.
5. Peer ownership (do not edit): backend/internal/engines/instrules/** (session -0b; its conflictOf has a 'needs a reader (M9)' path: m89-01 may call into it only through a new exported hook, ask the lead first); PlumbShell Window/Chrome, Window/Views, Components/CategoryBar, Library/*, MarkKey/* (ui/sweep, unlanded); tests under engines/indexer/store/service/daemon/server (session -ea tq-02/03: they add *_test.go; you may add your own tests in your packages).
6. Tests: write basic focused tests for what you add and run only those (go test -count=1 -run '<yours>' ./<pkg>); no suites. Keep go build ./... and go vet on your packages green; Swift: tools/agents/slot run -- swift build (package) or the app xcodebuild in the handover.
7. Never claim AI output is fact: label 'hypothesis', show model/route/prompt/date in Why?, 0 bytes leave the Mac, every screen works with AI off (APP_DESIGN line 341, §11.13).
