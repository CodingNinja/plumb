# m3b-26: acceptance tests for snapshots, links, generated docs and nested repos

The four acceptance tests (TestM3bNotYetInMain, TestM3bLinkResolutions, TestM3bGeneratedDocs, TestM3bNestedRepoNotIndexed) passed against the M3b packages as they stand: no production defect was found, so no source fix was made.

Choices:
- NotYetInMain is read through a snapshots.Builder built over the cold index's stores (the pipeline does not expose its builder). It only reads, so it shares no state with the pipeline.
- `renamed_to` is a repository path; the fixture's `suggestion` is relative to the linking document, so the test joins it with the document's directory before comparing.
- Generated groups are matched by reason substring (linguist, marker, template) per directory, with page counts from the expectations.
