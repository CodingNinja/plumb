# ac-06: Plumb's matching reads the corrections file first

Design: design/ideas.ai-curator.md section 3. Rule: attribution.Decide, a Person source wins outright (ac-02).

- **Where the file is read.** Once per run, at the L2 frame, from the main worktree (`curation.Read`), the same
  way `.plumb/annotations.json` is read. It reaches the engines as `derive.L2Env.Curation`. One file for every
  snapshot, so an Accept takes effect on the next run without a commit. A missing or invalid file means no
  corrections (logged), never a failed run.
- **First kinds applied: membership and source of truth** (the System page's worst guesses, ac-03). The
  `subsystem_coverage` engine (L2) already re-derives the raw systems to apply the human overrides; it now applies
  the corrections after them (`subsystems.ApplyCuration`). Membership puts a document in that one system as a direct
  member (reason "You chose this") or, with "none", in no system. A source of truth sets
  `subsystems.canonical_doc_id`, which the L1 engine never set, and makes the document a member.
- **Deleting an entry restores the guess.** Each applied correction leaves a `curation ...` reason in the system's
  derivation; a later run that finds one re-derives from scratch, like the override reasons.
- **The System page.** `sourceOf` asks `chosenSource` first: a chosen document is shown outright (no bar, no
  rival), "none" says "You chose no main document for X." The summary treats a chosen document as about the system.
- **Quiet check.** `runMark` keeps a fingerprint of the corrections file, so a periodic check is never skipped
  after the file changed, even when the scan cannot see it (ignored, not committed).
- **Not yet:** code-file membership, summary, doc kind, claim target and thing owner corrections, and the topics and
  link engines. Each follows the same shape: read `L2Env.Curation`, apply after the guess, leave a reason.
