The one clear action of a view, and its quieter companions.

Web rendition of the app's primary action (`dsProminent`, the system's prominent glass button) and its secondary buttons. Hand-written from `Glass/DSProminent.swift` and the quality bar; the app itself uses native system buttons.

## Use
- **One `pl-button--prominent` per view.** If two things look primary, neither is. Everything else is `--secondary` or `--plain`.
- A button names what pressing it does, as a verb: "Get early access", "Show in document", "Try Again". Never "Submit", "OK", "Learn more" or a bare noun.
- A button that opens a dialog or a further step ends with an ellipsis: "Choose a folder…".
- While it works, the label says so ("Sending…") and the button is disabled. When it's done, the result appears where the person is looking, in a sentence.
- On the deep `brand-navy` band, wrap the group in `pl-on-navy`: the primary button becomes paper on navy.

## You provide
The label, and an `href` (use `<a>`) or a `type` and handler (use `<button>`). Minimum height is 44px (`ds-metric-rowRegular`); `pl-button--compact` (32px) is for headers and dense rows only.

## Don't
- Don't colour a button with a signal colour. Accent means "you can press this", never a state.
- Don't put an icon in a button unless the same icon appears beside the same words elsewhere.
