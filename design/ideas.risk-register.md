# Idea: a risk register that keeps itself honest

PO 2026-11-28. Status: idea, not scheduled. Decided (PO 2026-11-28): risks get their own page and a section on
each System page; Plumb also predicts risks, shown apart from the written ones.

## The idea
Teams write their risks down: a risk register, a "Risks" section in a design doc or RFC, the "bad" consequences
of a decision. Then nobody looks again until one happens. Plumb already reads those documents. It can gather every
written risk into one register, keep each one tied to the place it was written, and notice when something in the
project suggests a risk is starting to happen or has gone stale. The register stays in the team's own Markdown;
Plumb never becomes a second place to type risks.

## What a risk is in Plumb
A fourth kind of knowledge, beside Systems, Decisions and Ideas, built the same way:
- **Found only where someone wrote it:** a heading called Risks, a table with likelihood / impact / mitigation
  columns, a decision's "bad, because" lines. Plumb never invents a risk from ordinary prose (precision over
  recall). AI may later suggest risks, always labelled as a suggestion.
- **Holds what a register holds:** title, likelihood, impact, mitigation, owner, the project area it belongs to,
  the document it came from, and a status: open, mitigated, accepted, happened, retired.
- **Status comes from the document,** so the team changes it where they already write. A person can also set it
  in Plumb, recorded like other judgments.

## Keeping it honest (the part a spreadsheet can't do)
- **"Is it happening?"** Each risk gets watches, the same machinery as a decision's "Is it still true?": Plumb
  suggests a few from the risk's own words, the person switches them on or off, and only text added after the risk
  was written counts.
- **Reviewed or forgotten:** a risk with no edit or review for its review period says so in plain words.
- **Out of date:** a risk whose mitigation names a file, function or document that no longer exists says so.

## How it reads
- Health words, not scores: "Open · watching 3 things · last reviewed 4 months ago", "Something it describes
  changed last week". No risk number that moves with every index run.
- Names follow the profile: "Things that could go wrong" for the plain profile, "Risks" for developers.
- Its own page (cards plus a list, likelihood × impact as a sort and a lens, not a heat map), and a Risks section
  on each System page.
- Today gets only what needs a person: a watch hit on an open, high-impact risk, or a high-impact risk nobody has
  reviewed. Ranked by reach like everything else.

## Predicted risks (PO: yes)
Plumb also points out risks nobody wrote down, from signals it already has:
- docs in an area that go stale whenever its code changes (the decay statistics);
- knowledge that exists only on one disk, never committed;
- claims at risk on a system, and decisions whose watches keep firing;
- a heavily depended-on document or project area with no written risks at all.

Rules, so the register stays trustworthy:
- **Always shown apart and labelled:** a separate "Plumb noticed" group, never mixed into the written register,
  each with the evidence it came from and a plain "why Plumb thinks this".
- **Only where the signal is strong** (the decay rules already require enough history and a clear lift), so the
  group stays short. Precision over recall still holds.
- **The person decides:** Dismiss (remembered), or Add to the register, which copies a ready-to-paste register
  entry or opens the risk document in the editor. Plumb never writes into the repository itself.

## Scope
| Part | Size |
|---|---|
| Extraction rules for risk sections and tables | Small |
| Risk table, list and detail operations | Medium (same shape as decisions) |
| Watches for risks | Small (reuses decision watches) |
| Risks page, card, System page section, lens | Medium |
| Today items for watch hits and unreviewed risks | Small |
| Predicted risks ("Plumb noticed") from existing signals | Medium |

## Seam to keep now
Knowledge kinds share one shape (source, status, project area, watches), so risks, and later others such as
requirements or open questions from design/ideas.architect-mode.md, are additions rather than new systems.

## Decided
- Own sidebar page plus a Risks section on each System page (PO 2026-11-28).
- Predicted risks show, apart from the written register and labelled (PO 2026-11-28).
