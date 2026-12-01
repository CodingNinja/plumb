One document on one line: what it is, where it lives, and whether it can be trusted, in columns that line up down a list.

Hand-written from `Components/Rows/DocumentRow.swift` (44px two-line row, 8px by 12px padding, 10px gaps, hover wash `ds-bg-hover` with radius `ds-radius-m`; compact single-line variant at 28px).

## Rules
- Title in `bodyEmph`, path in `captionMono` and `ds-label-tertiary`, truncated in the middle.
- The trailing marks sit in fixed columns so they scan vertically: badge, health mark, age.
- Age is always words ("3 weeks ago"), never "3w".
- Each mark has a tooltip. Row height never changes on hover.
- Superseded and archived rows drop their title to `ds-label-secondary`.

## You provide
Title, path, category, optional authority pill, health mark, age in words.
