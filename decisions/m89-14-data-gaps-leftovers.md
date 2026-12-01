# m89-14: data-gap leftovers

- Keyword watches now also match code symbol names: hit source `symbol`, copy "defines <word>". A keyword matches one whole
  word of a symbol's name (camel and snake case split: ProcessPayments, process_payments). Only read when an enabled keyword
  watch exists; source files only; at most 50,000 files and 500 symbols per file (scale rule). Not measured on a large repo.
- Ideas from commits take the source commit's committer date, reported as `first_seen` (the closest existing source value;
  no protocol change). Agent ideas without a commit still have no date.
- Removed the unused `systems.map.basis` string (SystemsMap.xcstrings).
