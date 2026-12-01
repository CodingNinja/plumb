# PO approvals, 2026-11-26: spec edits and decisions (lead-38)

**Date:** 2026-11-26, about 01:05 AEDT.
**The PO's words:** "approve all, yes to 8 as well".

The PO approved the 12 items below. Items 1-8 changed the spec (task lead-38); 9-12 need no spec edit and are recorded
as approved. **The decision files named below are now reflected in the spec** (`design/APP_DESIGN.md`,
`design/amendments/AM1-go-core.md`, `design/BUILD_PROMPT.md`), so their "Spec update", "Spec delta" and "Spec note"
paragraphs are done; the decision files themselves are unchanged.

1. **⌘1-⌘9 follow the visible sidebar.** Source: `decisions/lead-23-shortcuts-follow-sidebar.md`. Spec: APP_DESIGN §4.4
   (rows numbered in display order), §4.7 (⌘1 … ⌘9 row), §4.8 (Go menu row), D-IA row in the decisions table.
2. **Timing checks are recorded warnings until the M12 performance pass.** Source:
   `decisions/lead-33-timing-checks-warn-only.md` ("Spec delta"). Budgets keep their numbers. Spec: BUILD_PROMPT §6
   (new general rule in the milestone rules; M0 spike-hook, M0b hook p95, M2 storm, M5 `check_prior_decisions`, M6 first
   paint, M7a triage, M7b FTS p95, M8 hook p95); APP_DESIGN §14 (new general rule before the quality bars), §16 rows
   M0, M2, M5, M6, M7a, M8, and the M0 spike gate sentence in §8.2 (`plumb-hook`).
3. **`links.target_path` is the target as written; resolution lives in `link_resolutions` per snapshot.** Source:
   `decisions/m3b-27-path-independent-content.md` (Decision, Spec note). Spec: APP_DESIGN §9.2 `links` and
   `link_resolutions` schema text.
4. **Additive indexes** `link_resolutions_target` (migration 0003), `minhash_bands_content` and the other cascade-key
   indexes of migration 0004, and `links_content` (migration 0002). Sources: `decisions/m3b-27-path-independent-content.md`,
   `decisions/lead-20-generated-docs-hang.md`. Spec: APP_DESIGN §9.2 schema listing.
5. **Three contrast hex adjustments** (`label.tertiary` dark `#909098`; Increase Contrast `syntax.keyword` light
   `#A8389F` and `syntax.comment` dark `#8B98A4`). Source: `decisions/m6b-02-contrast-hex-adjustments.md`. Spec:
   APP_DESIGN §5.4.1, §5.4.9 (new Increase Contrast line), §5.11 (syntax row).
6. **Seams 51-58 are binding rules.** Source: `design/architecture-seams.md` section G (lessons rule 14). Spec: AM1 §12
   (new group "Packs and the knowledge graph", S51-S58, one entry each).
7. **The menu bar extra is not required (Apple HIG).** Pause/Resume Watching also in the Repository menu and the Dock
   menu; reopening the app always shows a window; Settings › General "Show in menu bar" (default on; replaces "Show
   menu bar extra"). Reason: the system can hide menu bar extras (for example behind the MacBook notch). Spec:
   APP_DESIGN §4.10, §4.8 (Repository menu), §4.9 (menu bar extra row, new Dock menu row), Settings › General (§4.5.21).
8. **Ask gains "How does X work?" (`explainArea`).** Resolves everyday words to a system or topic, returns capsule-style
   rows, plain language first (3-6 steps, code names behind a disclosure), says so and labels inferred when docs are
   thin and offers "Ask my agent to write this doc". Still M13, ship-if-green, every sentence cited. Spec: APP_DESIGN
   §11.9 (operator table), §4.5.18 (Questions gallery, first suggestion). §3.4 item 4 only says "Hybrid search
   (embeddings) and Ask" and names none of Ask's parts, so it is unchanged.
9. **m3b-24: path-only file kinds for now.** Source: `decisions/m3b-24-file-kinds.md`. No spec edit.
10. **m3b-25: the `renameRewrite` reading.** Source: `decisions/m3b-25-fresh-facts.md`. No spec edit.
11. **m7a2-06: audit scope.** Source: `decisions/m7a2-06-audit-scope.md` (in the m7a2-06 task). No spec edit.
12. **m7a2-06: menu bar panel test window.** Source: `decisions/m7a2-06-menu-bar-panel-window.md` (in the m7a2-06 task).
    No spec edit.
