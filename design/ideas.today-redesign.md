# Idea: Today, redesigned (PO 2026-11-27: "will we win an award for this list? How would Jony Ive build it?")

Status: concept for the PO; build after the current agents. Lead's honest answer: today's version would not win.
It is an inbox of 939 cards with chips and counters. It hands the person the whole pile and asks them to sort it.

## The idea: Today is a morning briefing, not an inbox
- **Opens with a sentence, not a number:** "Good morning. Three things in telltale are worth your judgment
  today." Plumb has already done the sorting.
- **A handful, ranked by consequence:** at most 3 to 7 items, chosen by impact (what's read most, what agents
  rely on, what changed under it), shown large and calm, with whitespace. Everything else waits, out of sight but
  counted honestly.
- **Like things stack:** "196 new documents to look at" is one stack with one action ("Look through them",
  "Mark all as known"). "The same claim fails in 12 docs" is one decision that fixes all twelve. These work like
  notification stacks and Mail categories.
- **One thing at a time:** selecting an item gives it the stage. The claim sits on the left and the evidence
  (the code or doc as it is now) on the right, with the difference highlighted. Below is one obvious decision in
  plain words: "Update the doc", "This is still true", "Not important". Keys: ↩ for the main choice, ⌘1 to ⌘3,
  J and K to move on. The next item slides in. It feels like going through a short stack of cards, not managing
  a database.
- **An ending:** when the handful is done, Today says so. "That's everything for today. Plumb resolved 41 things
  on its own this week." A quiet summary of what was handled, and the person closes the window feeling done.
  Reminders and Things are the model.
- **Calm while Plumb works:** no counts until checks settle (b2-39), and nothing jumps.
- **Plain words and a mark that explains itself, everywhere** (CLAUDE.md). Profiles change the register: the
  reader sees "This page may be out of date"; the developer sees the finding kind and the snapshot.
- **History you can open:** "Resolved this week" and "Later" expand inline into quiet lists, never a dead click.

## What it needs
Ranking by consequence (the impact engine already scores reach), grouping like items (same finding kind and
cause), and a focused item view. Mostly a client redesign on top of the existing Today data; one ranking field
from the daemon if needed.
