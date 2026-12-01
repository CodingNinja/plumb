# m89-03 AI reading surfaces

1. AI calls go through `AIReadingSource` (ai.results.get + ai.request), not ShellBackend (Core/ is out of scope and every backend would need it). `PlumbV1Client` conforms; a host passes it in.
2. One model per surface (`AIReadingModel`): reads saved answers, else asks at `visible` priority, re-checks at 3/8/20/45 s then stops (bounded back-off, no tight loop). Failure to ask reads as "No summary" because the page is complete without AI.
3. Every AI sentence carries a "Hypothesis" tag (tooltip says what it means) and a Why? popover: model/route line from plumbd, instructions version, date written, bytes that left the Mac (always "Nothing"), what the checks left out.
4. Briefing narrative: citations are numbered links "[n]" after each sentence; briefing-count sources are not links (nothing to open). A sentence with no source never arrives (plumbd drops it).
5. Strings: Resources/AI.xcstrings, plain words ("Summarising…", "AI summaries are off. Turn them on in Settings.").
