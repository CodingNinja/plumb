# lead-161: the two Conflicts counts

Finding (read from the code, not measured at run time):

- The sidebar row "Conflicts" (`SidebarModel.row(for:)`, `shownCount("conflicts", \.conflicts)`) shows the daemon's
  `SidebarCounts.conflicts` from `repos.summary`: open conflict items of the Today queue (the demo daemon counts
  `ItemConflict` and `ItemInstructionConflict` items that are not resolved or hidden). The real daemon does not compute
  it yet (`not_computed` in `service/repos/ops.go`), so the sidebar shows it as unknown there.
- The Conflicts lens count on the Findings page (`FindingsLens.counts(of:)`) is worked out in the app from the findings
  the page has loaded: a finding in the consistency or authority category, or whose rule id contains "conflict", in the
  states the filters show (open by default). It is a count of findings, not of queue items, and it moves with the filters.

So they count different things and can differ. The Findings page cannot read the daemon's number without a second
`repos.summary` call, and swapping the lens chip to the daemon's number would make the chip disagree with the list beneath
it, which is worse (the chip must match its list; that is what a lens count is for).

Chosen (what Mail does with a smart mailbox count versus a list that is filtered): keep both sources, and say so in
plain words. The lens's tooltip (`findings.lens.conflicts.help`, both wordings) now says the number counts the ones in
the list below and follows the filters, and that the sidebar number counts every open one. The sidebar row's tooltip and
VoiceOver label already name the count as the open ones.

Follow-up for when the daemon computes `conflicts`: make `findings.list` and `repos.summary` share one definition of a
conflict (the daemon's), so the two numbers agree while the filter is "open". Not done here: it needs a backend change.
