# site-02: the change buttons say what pressing does, without aria-pressed

## Context
BRIEF 8.3 asks for the three change buttons to be toggles with `aria-pressed`, and `demo.ts` gives each button two
labels: "Rename the function" and, once pressed, "Undo the rename".

## Decision
The buttons change their label to say what pressing does next and do not carry `aria-pressed`.

## Why
WAI-ARIA's Authoring Practices (button pattern) say a toggle button's label must not change with its state, or a
screen reader says "Undo the rename, toggle button, pressed", which means two things at once. Apple's own controls
that switch an action do the same as this (View > Show Sidebar / Hide Sidebar). The copy's verbs follow the design
system's rule "buttons are verbs that say what pressing does". The change itself is announced in the polite live
region (`done`, then the finding), and the code shows it underlined. Spec change for the PO's approval.

## Revisit if
The lead prefers fixed labels with `aria-pressed` (then the "undo" words would go).
