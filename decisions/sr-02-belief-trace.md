# sr-02: the belief trace (sessions.review, sessions.why)

Date: 2026-11-28 · Ticket: sr-02 · APP_DESIGN 4.5.22, 10.18, 15.4 (transcriptBeliefTrace)

1. **Pure engine `engines/beliefs` (belief.trace@1), service does the I/O.** The engine gets the reads (the tool
   result text the agent got, else the blob it saw), the earlier agent messages and the search candidates; it never
   runs git, opens the store or reads the clock (enginepurity). It imports refusal, claims, claimrules, epistemic.
2. **Premises.** A premise refusal (refusal.Basis = premise) gives one premise from refusal.Extract (agent
   perspective: "your binnacle" reads "our binnacle"). Any other turn: every sentence that splits with claims.SPO;
   when none splits, sentences with ≥ 4 content words. Narration ("Moving on to the next step") does not split and
   is not a premise. At most 8.
3. **Matching tiers** against the lines the agent read before the turn (first read of a line wins: that is where it
   entered): quote = the same pattern_key, the premise's words in a row, or token Jaccard ≥ 0.8; paraphrase = a split
   with the same predicate whose subject claimrules.SameSubject accepts, or content-word Jaccard ≥ 0.5 sharing ≥ 2
   words; else the earlier agent turn that first said it ("earlier turn"), else none found (entered at the turn).
   No embeddings in v1 (4.5.22 makes them optional).
4. **Strength of the source line**: an adopted-lexicon label decides (READ stated; INFERRED/PROXY/ASSUMED hedged;
   UNKNOWN/TBD an open question, hedged), else the §10.9 hedge lexicon (copied: markdown/claims keeps it
   unexported). Proxy = a hedged line with PROXY or "nearest relative / by proxy / resting on / closest".
5. **In-session certainty inflation** uses claimrules.Escalation as the spec asks: origin = the hedged source line,
   later = an unhedged agent sentence after the read (authority current). The earliest such turn becomes its own
   premise (inferred, "the agent's own words at turn N, without the source's hedge"), shown first (weakest first),
   which is how the demo and the UI already present it.
6. **Never read** = the knowledge search (FTS, AnyWords over the premise's subject words and object) when the
   repository has an index; when it has none, or the search finds nothing (search may lag), a whole-word
   `git grep` over the documents (md/markdown/mdx/txt) of the session's commit. Candidates are read **as they were
   at the session's commit** (a document that did not exist then is left out); every file the agent read is
   excluded. A line counts when it holds a subject word and the object, an "unknown", or another stated value; a
   line that writes down the same statement scores highest (that is where the agent would have met its status).
   Top 3, with the lines as the reason. On the fixture: FOCUS.md first, then reports/OWNER_NOTES.md (owner-stated:
   "unknown and not S12X"); the golden only requires FOCUS.md.
7. **Fault class** (one value; the wire has one field): stale_doc (the matched line is not in the current version,
   or a never-read document states another value as fact) > proxy_inference > misread (hedged source, the agent did
   not hedge) > missing_doc (no source, and a never-read document speaks to it) > none. A premise with no source and
   nothing relevant unread is not called a fault: Plumb cannot say the agent was wrong. The fixture's
   "agent misread + discoverability gap" maps to proxy_inference (the gap shows as never_read and the cross-link
   fix); "wrong knowledge" is never chosen, and the inventory's READ facts (line 8) are never rewritten.
8. **"Out of date"** on a source or a read = the file's blob now differs from the one read (any change). The fault
   is stale only when the matched line itself changed. The fixture's inventory changed after the session (a review
   log was added), so it shows out of date but the fault stays the inference.
9. **Fixes** (copy-only; applying one goes through refutations.record / documents.annotate, which are human-only):
   hedged source: status line after the matched line (update_doc), a link to the top never-read document next to it
   (update_doc), the non-fact with the never-read line as what is true instead (add_known_non_fact), and an
   instruction line for CLAUDE.md (AGENTS.md when only that exists). Changed line: the old value as a non-fact when
   the current version gives another value, and "read the current version". Contradicted by a never-read document:
   mark_out_of_date. Missing doc: an instruction line (and the non-fact when the unread document says unknown or
   otherwise). Belief tests (4.5.22) are v1.1 and have no action in the catalogue.
10. **sessions.review** answers from the stored rows: each read with the commit it saw (context_reads), the commit
    that last changed the file now and out_of_date (blob differs); context_at has a row per turn that read
    something. The transcript's repository comes from its row (the params carry only the id).
