# fp-46c: the Quality tab's measures

v1 shows six counts from ops the app already reads. No score, no history, no export (Quality Report is post-funding).

| Measure | Op | Rule | Button |
|---|---|---|---|
| Documents out of date | documents.list | freshness = stale, "of" all documents | Documents |
| Documents that may be wrong | documents.list | validity = evidence_broken or suspected_inaccurate | Documents |
| Things to check | findings.list | counts.confirmed + counts.suspected | Things to Check |
| Systems without a source of truth | systems.list | no source_of_truth_doc_uid, "of" all systems | Systems |
| Systems with competing documents | systems.list | competing > 0 | Systems |
| Decisions written down | decisions.list | total count | Decisions |

Each measure loads on its own: the header says "Measuring… N of 6" until all are in; a failed one says so and offers Try Again.
Not used: authority via kinds and repos.summary (v1 stays lean). The buttons open the page; they do not yet pre-filter it (the Documents page has no filter route).
The window passes the backend and scope in through `repositoryQualityContext` (set in ShellWindowRoot's `.repository` case).
