# fp-55i: AI picks each system's icon
Done: `Navigation/Icons/AIIconPicker.swift` (SystemIconPicking over ai.request). Keyword matcher shortlists 12 symbols; the model
(answer.cite on the system's folder, with a question naming the shortlist) picks one; anything outside the list, AI off, not
ready or no answer in ~14s returns nil so the keyword pick is stored. After one failure it stops asking for 5 minutes.
`SystemIconInput.repoID` (store fills it), `SystemIconStore.usePicker` (first call wins), wired in `Knowledge/SystemsScreen.swift`
when the window has a daemon backend.
Not done: there is no dedicated icon task in plumbd, so this reuses answer.cite (hand-tested only; the PO tests by hand).
A stored pick is never recomputed, so a model that answers late loses to the keyword pick. No tests (PO 2026-11-30).
