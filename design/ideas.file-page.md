# Idea: a page for every code file (PO 2026-11-27)

Clicking a link to a code file (`decomp.c`, `runner.py`) opens that file's own page in Plumb, the same way a
folder has a page (design/ideas.directory-links.md). Think of it as "what does our knowledge say about this file?".

## The page
- **Header:** the file name and path, a kind glyph, its system (from the folder or source-of-truth mapping), and
  when it last changed and by whom (plain words, e.g. "Changed 3 days ago").
- **"Documents about this file":** every document that links to or mentions it, each with the sentence that does
  it, newest first. A non-technical reader sees why the file matters without reading code.
- **Decisions and ideas** that name it, and the **system** it belongs to (cards that link through).
- **What needs attention:** findings tied to it (claims about it that are now false, docs out of date since it
  changed), with the usual actions.
- **The code itself:** a read-only, syntax-coloured view below, collapsed into a short preview for the reader
  profile and expanded for the developer profile. It carries the profile seal (design/ideas.user-profiles.md).
- **Actions:** Open in Editor, Reveal in Finder, Copy Path, Ask "why did it say no" context if relevant.
- The reader jump bar works here too (repo › folder › file).
- A file Plumb knows nothing about still gets the page, with honest empty sections ("No documents mention this
  file yet").

## Builds on
The folder page (b2-40), probable link targets (b2-41), the impact engine (docs affected by a file) and the link
index (which docs reference a path). No new storage; at most one op, e.g. `files.page {repo_id, path}`.
