# m89-15: putting the M9 AI on screen (hookup decisions)

1. **One AI store per window, in the environment.** `AIReadingStore` (PlumbShell/AI) keeps one `AIReadingModel` per
   task and subject (cap 400, oldest dropped), made on first use, so scrolling back or reopening a card never asks
   plumbd twice. `ShellWindowRoot` sets `\.aiReadings` last in its modifier chain (detail, inspector and palette all
   see it). Nil without a daemon (previews, fixtures): every AI surface is then absent. The store reads `ai.enabled`
   on each destination change; while it is false no model is made and nothing is asked.
   *Revisit if* AI readings need to outlive the window (a shared app-wide cache).
2. **AI off or unavailable shows nothing on screens.** Hosts wrap the views in `AIOffHidden`; Settings › Intelligence
   is the one place that says why (card rule; §11.13 "every screen works with AI off").
3. **Cards and folder rows are quiet; the reader header and change explanations say every state.** A grid of
   "Summarising…" lines is noise (Mail, Finder and Photos never caption every item with progress), so a card or
   folder row shows its one-liner only once written (`AIQuietReading`). The reader header shows Summarising…, nothing
   to summarise and Try Again, because the person is reading that document. *Revisit if* users miss that summaries
   are coming (then one line in the Documents footer, not per card).
4. **The card one-liner sits under the card, not inside it.** `KnowledgeCard` (PlumbDesign) has no slot and is
   another owner's; a caption under a grid item is the Finder/Photos pattern. It carries the Hypothesis tag and Why?.
5. **Timeline: the explanation appears under the selected document change only.** `change.explain` is costly
   (map-reduce on device); asking for every visible row would queue dozens of jobs. Selecting a row is the "older on
   demand" of §11.4, like Mail's preview of the selected message.
6. **Today: the overview paragraph for a single repository; All repositories says, in one line, to pick one** (only
   when AI is on). A change card's explanation shows on the card's own stage (BriefingFocusView) for
   `significant_change` / `new_document` items whose evidence names a commit.
7. **"How does ___ work?" lives in the palette, the app's one question field.** Typing "how does billing work?"
   answers above the results, half a second after typing stops (no model run per keystroke), with numbered sources
   that open in the reader. The empty palette offers "how does <first system> work?" as an example when AI is on.
   `QuestionsGalleryView`'s own text field is not hosted: a second field inside the palette would be two places to
   type one question (HIG: one search field; Spotlight answers inline). Its answer view (`ExplainAnswer`) is reused.
   *Spec delta for PO:* the card asked to host QuestionsGalleryView; this hosts its question and answer instead.
8. **Settings › Intelligence reads the on-device model through a seam, not a dependency.** PlumbShell defines
   `OnDeviceModelReporting` + `OnDeviceModelReport.current`; the app's `OnDeviceAIStatus` conforms (OnDeviceAI.swift)
   and is registered at launch, worker or not. PlumbShell does not link PlumbIntelligence/FoundationModels, so the
   shell stays AI-provider agnostic (architecture seams).
9. **Reader header slot.** PlumbRender gains `\.readerHeaderAccessory` (nil by default, present version only); the
   Mac reader window fills it with `AIReaderSummary` over its own connection's store.
