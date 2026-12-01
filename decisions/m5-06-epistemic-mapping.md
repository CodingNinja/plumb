# m5-06: epistemic mapping choices

Context: §10.9 maps labels to asserted/hedged/speculative/open_question, but claims.assertion has only three values.
Decision: an open_question label overrides to assertion speculative and sets Override.OpenQuestion so the claims engine also records an idea. When several adopted labels apply to one claim the weakest wins (never upgrades certainty). Occurrences outside the lexicon are ignored by Adopt.
Why: fits the claims CHECK; P8 hedge preservation says labels must not raise certainty.
Revisit if: the spec gives open_question its own assertion value.
