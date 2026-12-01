A ring whose arc length is a document's health score, with the reason always one step away.

Hand-written from `Components/Signals/FreshnessRing.swift` (sizes 16, 28 and 56px; line widths 2, 3 and 5px; arc from 12 o'clock, clockwise, round caps; track in `ds-label-quaternary` at 40%).

## Rules
- **No unexplained numbers.** A score is always shown with its arithmetic or one click from it: "100 − 18 − 12 − 6 = 64", each term a fact someone can open.
- The number inside is never coloured; only the arc is. The state word sits beside the ring.
- Nothing to measure: a dashed track with no arc, and the words "Not checked yet".
- The arc may fill once when it first appears (`ds-duration-ringFill`, ease-out). It never pulses, loops or counts up, and under Reduce Motion it is simply drawn.
- A ring is not a hero. Don't open a page with a giant score; lead with the state word and the reason.

## You provide
Size (16, 28 or 56), the score 0 to 100 or none, the tone class (`pl-tone-ok`, `-watch`, `-act`, `-neutral`), and an `aria-label` in words ("May be out of date, 64 of 100").
