// Package history reads commit history and tree differences through the git runner (APP_DESIGN §10.2): the cold
// first-parent walk, incremental walks over new and old tips, commit trailers and agent attribution rule 2, the
// TreeDiffer and the LineCounter. It never fetches and never writes.
//
// Normal mode asks the walk for `--raw -M50%`. In a partial clone (repo.Facts.PartialClone) it asks for
// `--raw --no-renames` only: rename detection reads blobs, and git 2.40 lazily fetches the missing ones even with
// GIT_NO_LAZY_FETCH=1 (V49). A move is then a delete plus an add.
//
// Line counts are never part of the walk or of the TreeDiffer: `--numstat` makes git diff the contents of every
// changed file, and a history holds many large files whose kind nothing uses (logs, data, media). The LineCounter
// counts lines for exactly the paths the caller names, in a few batched commands, and treats a file over
// BigFileBytes as binary without reading it. In a partial clone it counts nothing (numstat reads blobs).
package history
