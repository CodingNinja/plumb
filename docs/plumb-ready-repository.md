# Setting up a project so Plumb reads it well

Plumb reads the documents in your project and tells you what is current, what changed and what needs a look. You do
not need to set anything up for Plumb. If you write your plan the way most careful teams already do, Plumb
understands it. This page says what that looks like.

It works for a new project that is still only documents, and for an old one. The last section is for AI agents.

## 1. Plumb reads. It never writes to your project.

Plumb does not add files, edit documents or change your history. There is nothing of Plumb's to put in your
project: no settings file, no special comments, no "this is a new project" switch.

## 2. Write the plan as documents

Put a `README.md` at the top. Add a `docs/index.md` that links to every other document. Then sort the documents into
folders by what they are for. Plumb reads the folder name to know what a document is.

| Folder | What goes in it |
|---|---|
| `docs/decisions/` | One file for each decision you made |
| `docs/specs/` | What each part must do |
| `docs/plans/` | The order of the work |
| `docs/proposals/` | Ideas you are still weighing |
| `docs/research/` | What you looked into |
| `docs/notes/` | Working notes. Plumb treats these as notes, not as rules. |
| `docs/archive/` | Old documents you keep but no longer follow |

You do not need every folder. Add one when you have a document for it.

## 3. Name what you plan to build

When you know the name of a file or folder you will create, write it in backticks in a document, for example
`core/units.py` or `web/src/tokens.ts`. Do it as soon as you know it.

Plumb lists these as **not built yet**. It is information, not a fault. When the file appears, Plumb notices and
takes it off the list.

Plumb only says a named file is **missing** when the file used to exist and was deleted.

Plumb also treats a folder as a planned part when at least two documents name files inside it. Two things to know:

- A name needs a slash to count, such as `api/routes.py` or `api/`. A bare word is not read as a file.
- Names like `HTTP/2` are not read as folders. A name with two parts counts only if the last part has a file ending
  (`.py`) or is written as a folder (`api/`).

## 4. Add a layout list to the architecture document

In your architecture document, add a list with one line for each top-level folder. Write the folder name with a slash
at the end, then a few words on what it is for. Put the list inside a code block (three backticks above and below)
and use at least three lines.

```
tidewatch/
├── core/     units and tide maths
├── ingest/   downloads and cleans the readings
├── api/      the web service
├── web/      the pages people see
├── tools/    small helper scripts
└── tests/    checks
```

Plumb shows each folder as a **planned** part of the project until it has files. Then it becomes a real part
automatically.

Plumb skips folders that hold data or tools rather than the project's own parts, such as `data/`, `tests/`,
`node_modules/` and folders that start with a dot. If a folder is listed but already has files, Plumb shows it as a
part that exists.

## 5. Write each decision in its own file

Use `docs/decisions/0001-short-title.md`, then `0002-...`, and so on. Start the file with
`# ADR-0001: Title`. Use these headings, in this order:

1. Context
2. Considered Options
3. Decision
4. Consequences

Write each option on one line, in one of these forms:

- `- SQLite. Chosen: one file, no server.`
- `- PostgreSQL. Rejected: a server to run.`
- `- Dagster. Deferred: until we have more than one data source.`

If your project already keeps decisions another way, Plumb reads those too:

- **A `decisions/` folder at the top of the project**, with files named in words instead of numbers
  (`decisions/ui-02-mark-legend.md`). Plumb reads the Context, Decision and Why parts, whether they are headings
  (`## Decision`) or lines that start with the word (`Decision: ...`). Files in folders inside it, such as
  `decisions/verify/`, are read as ordinary documents.
- **Files named with a date**, such as `2026-11-27-use-sqlite.md`. Plumb takes the date as the day it was decided.
- A `README.md`, `index.md` or any file with `template` in its name is never taken for a decision.

Plumb knows each decision by its file name: `0001-short-title.md` is decision 0001, and a file without a number is
known by its whole name. **Don't rename or renumber a decision file once it exists.** Plumb would treat it as a new
decision and lose what you told it about the old one. Change the title inside the file instead; that is safe.

Call a rejected thing by its proper name, such as `Dagster` or `PostgreSQL`. Plumb then watches for that name coming
back in later documents and tells you, so you can check whether the old decision still holds. Plumb watches only
names that are rare in your documents. A word used in most documents is left alone.

## 6. Start each document with a few details

At the top of a document, between two lines of three dashes, write:

```
---
title: Ingest
type: specification
status: active
date: 2026-10-05
---
```

- **type** is one of: `decision`, `specification`, `plan`, `design_proposal`, `architecture`, `investigation`,
  `session_notes`, `readme`.
- **status** is one of: `accepted`, `proposed`, `active`, `planned`, `draft`, `superseded`.

Plumb reads `planned`, `proposed` and `draft` as "this describes the future".

If you leave these out, Plumb works out the type from the folder and the file name. The details just make it certain.

## 7. Keep one instruction file for agents

Put one file at the top, `CLAUDE.md` or `AGENTS.md`, that tells an AI agent how to work in the project. Use real
commands and real paths. Link the documents it depends on.

A path in this file that does not exist yet is fine. Plumb says "not built yet" and does not call the file wrong.
Plumb flags a line only when it names something that used to exist and was deleted or renamed.

If an agent wrote lines in this file, Plumb shows that and suggests a person read them. It makes one card for the
file, not one for each line.

## 8. Keep the main branch current

Commit to the main branch, or merge to it at least once a day. Plumb opens on the main branch. Work that sits only
on another branch shows as "Not yet in main", and the project can look nearly empty until it is merged.

## 9. Keep the real history

Start the history with your first commit. Move a file with `git mv` so its past follows it. Do not rewrite history
afterwards. Plumb uses the history to tell a file that was never built from one that was deleted.

## A worked example

This is a new project with documents and almost no code:

```
tidewatch/
├── README.md                  what the project is, links docs/index.md
├── CLAUDE.md                  how an agent works here
├── docs/
│   ├── index.md               links every document
│   ├── architecture.md        has the layout list from section 4
│   ├── decisions/
│   │   ├── 0001-store-readings-in-sqlite.md
│   │   ├── 0002-run-ingest-from-cron.md
│   │   └── 0003-write-the-service-in-python.md
│   ├── specs/
│   │   ├── units.md           names `core/units.py`
│   │   ├── ingest.md          names `ingest/noaa.py`
│   │   └── api.md             names `api/routes.py`
│   └── plans/
│       └── roadmap.md         status: planned
└── tools/
    └── check_docs.py          the only code so far
```

What Plumb shows for it:

- `core/`, `ingest/`, `api/` and `web/` are **planned** parts with no files yet. (`tests/` is left out on purpose.)
- `tools/` is a part that exists, with one file.
- `core/units.py`, `ingest/noaa.py` and `api/routes.py` are listed as **not built yet**. None is called broken.
- Each decision is read with its chosen, rejected and deferred options.
- `CLAUDE.md` shows as one card at most, not a pile of warnings.
- Today does not fill up with documents that were already there when you added the project.

## What you do not need

- A file that declares the project's structure.
- A "this is a new project" switch.
- Special comments.
- One fixed way to write "planned". Use the status words in section 6.

## Reading Plumb's results (for agents)

This section is for an AI agent that sets up or works in a project that Plumb reads.

**What each result means**

- **Not built yet.** A document names a file or folder that does not exist and never did. This is information, not a
  task. It is not an error. Create the file when the plan says to, not because Plumb lists it.
- **Missing.** A file that existed was deleted and a document still names it. Fix the document or restore the file.
- **Planned part.** A folder named in the architecture layout list that has no files yet. Nothing is wrong.
- **Out of date.** A document says something the project no longer matches. Check which one is right.
- **Written by an agent, not yet read.** A line in an instruction file was written by an agent and no person has
  looked at it. Ask the owner to read it. Do not mark it read yourself.
- **Decision watch.** A name a past decision rejected or deferred has appeared again. Look at the decision before
  you use the name.
- **Not yet in main.** The work is on another branch. Merge it, or tell the owner.

**Rules**

1. **Do not restructure documents to change what Plumb reports.** Do not rename, split, merge or reword documents
   to make a result go away. If a result looks wrong, ask the owner.
2. A result about a planned file is information. Do not create an empty file to clear it.
3. Plumb never writes to the project. Anything that changes it was done by a person or an agent.
4. If a result is wrong, say so to the owner. Do not guess what Plumb "wants" from what it shows.
