# b2-43: file page choices

- `files.page {scope, path}` (not `repo_id`): every read op takes a scope, so the file page works for a commit view too.
  Documents come from the link resolutions the Connections outline already reads (`InboundSources` by path), now shared
  as `inboundTo` in service/links. The sentence is the document's own line at the link's line (blob read, trimmed to 400
  bytes, best effort).
- `findings.list` gained an optional `path`: findings whose subject is the file or whose evidence names it. The file page
  uses it instead of a second new op.
- Code view uses the existing `code.peek` (first 400 lines). No syntax colouring: the reader has none for code.
- A link with a line number (`decomp.c:120`) still opens the editor at once; a link to the file opens the file page.
- The file page lives in the main window, so "repo > folder > file" is the window breadcrumb. The reader's jump bar is
  document-only and was not changed.
- The code toggle's profile setting (`file.code`) is registered by `FolderPage.registerSettings()`, which ShellScenes
  already calls, so no scene file changed.
