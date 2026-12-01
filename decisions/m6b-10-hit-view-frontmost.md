# m6b-10: the gutter hit view is raised after draws

Context: GutterHitView is added once at attach time. Views added later (wide block attachments, evidence accessories) sit above it and could cover pins and their clicks.
Decision: ReaderGutter.draw schedules a main-queue raise when the hit view is no longer the last subview; test theHitViewStaysAboveViewsAddedLater covers it. Fade times come from an injectable `now`, so tests do not depend on scheduling.
Why: a hook in ReaderNSTextView.didAddSubview would be tidier but is outside this task's scope.
Revisit if: ReaderNSTextView gets a subview-added hook, then raise there instead.
