# Finding key: right, wrong or noise, per rule

Ground truth for finding quality (design/ideas.finding-quality.md). It ranks fq-02..fq-06 and becomes the
regression gate (fq-07): a rule under 90% precision does not reach users directly.

## Use

    python3 tools/finding-key/finding_key.py export --repo ~/www/fish-mfd --out Evals/finding-key/fish-mfd.findings.json
    python3 tools/finding-key/finding_key.py report --findings Evals/finding-key/fish-mfd.findings.json --labels Evals/finding-key/fish-mfd.labels.json
    python3 tools/finding-key/finding_key.py list   --labels Evals/finding-key/fish-mfd.labels.json

Export is read only: it asks the running Plumb through `plumb check --format json` and never touches the data
folder. A finding is matched to its label by `rule|path|line|title`, not by id (ids change with content).

Labels: **real** (a person should act), **wrong** (the claim is false), **noise** (true or harmless, not worth
attention). Precision is real / all findings of the rule. Labelled by a model reading each finding's evidence and
the files on disk; 50 are marked "check" for the PO to spot-check. Recall (what Plumb misses) is a separate run:
a plain "model reviews the repo" pass, not built here.

## fish-mfd result (468 findings, 2026-11-29)

| Rule | Findings | Real | Wrong | Noise | Precision |
|---|---|---|---|---|---|
| consistency.claim_value_conflict | 16 | 0 | 16 | 0 | 0% |
| decision.tripwire_hit | 118 | 0 | 0 | 118 | 0% |
| instructions.absolute_unscoped | 4 | 0 | 3 | 1 | 0% |
| instructions.agent_written_unreviewed | 1 | 1 | 0 | 0 | 100% |
| instructions.not_built_yet | 1 | 0 | 0 | 1 | 0% |
| integrity.broken_link | 2 | 0 | 2 | 0 | 0% |
| integrity.missing_reference | 10 | 1 | 7 | 2 | 10% |
| orphan.no_inbound | 154 | 0 | 0 | 154 | 0% |
| orphan.unreachable | 155 | 0 | 0 | 155 | 0% |
| provenance.claim_lost_evidence | 2 | 0 | 2 | 0 | 0% |
| staleness.freshness | 5 | 0 | 1 | 4 | 0% |
| **All** | 468 | 2 | 31 | 435 | 0.4% |

By severity: medium 40 (2 real), low 155 (0), info 273 (0). Of 468 findings, 2 are worth a person's time.
Biggest waste: orphans (309) and tripwires (118), 91% of the list. Biggest false claims: "file was deleted"
(it is on disk, kept out of git on purpose) and "different values" (notation only).

Caveat: one repository. This repo is not in Plumb's repository list, and adding it writes to the real data folder, so it is not exported or labelled yet; a PO decision (`plumb add`) unblocks it.

## All labels

### consistency.claim_value_conflict (16)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| README.md and data-checks.md give different values for the same fact (contracts/features/README.md:99) | wrong | "sst" is the raw source column and "sst_c" the aggregated layer; two different names for two different things | check |
| README.md and synthetic-ocean.md give different values for the same fact (contracts/hotspots/README.md:118) | wrong | "window" is a hotspot rule type; "window_h" is a different thing (a polled-feed column); they are not the same fact |  |
| README.md and hotspot-rules.md give different values for the same fact (contracts/hotspots/README.md:47) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| README.md and hotspot-rules.md give different values for the same fact (contracts/hotspots/README.md:48) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| README.md and hotspot-rules.md give different values for the same fact (contracts/hotspots/README.md:49) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| README.md and hotspot-rules.md give different values for the same fact (contracts/hotspots/README.md:50) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| README.md and hotspot-rules.md give different values for the same fact (contracts/hotspots/README.md:51) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| README.md and synthetic-ocean.md give different values for the same fact (contracts/hotspots/README.md:51) | wrong | "window" is a hotspot rule type; "window_h" is a different thing (a polled-feed column); they are not the same fact |  |
| data-checks.md and README.md give different values for the same fact (docs/specs/data-checks.md:27) | wrong | "sst" is the raw source column and "sst_c" the aggregated layer; two different names for two different things |  |
| hotspot-rules.md and README.md give different values for the same fact (docs/specs/hotspot-rules.md:69) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| hotspot-rules.md and README.md give different values for the same fact (docs/specs/hotspot-rules.md:70) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| hotspot-rules.md and README.md give different values for the same fact (docs/specs/hotspot-rules.md:71) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| hotspot-rules.md and README.md give different values for the same fact (docs/specs/hotspot-rules.md:72) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs |  |
| hotspot-rules.md and README.md give different values for the same fact (docs/specs/hotspot-rules.md:73) | wrong | The same parameter names written with and without the unit suffix; the spec and the README agree, only notation differs | check |
| hotspot-rules.md and synthetic-ocean.md give different values for the same fact (docs/specs/hotspot-rules.md:73) | wrong | "window" is a hotspot rule type; "window_h" is a different thing (a polled-feed column); they are not the same fact |  |
| synthetic-ocean.md and README.md give different values for the same fact (docs/specs/synthetic-ocean.md:175) | wrong | "window" is a hotspot rule type; "window_h" is a different thing (a polled-feed column); they are not the same fact |  |

### decision.tripwire_hit (118)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/checks/README.md:42) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/checks/vectors/table/README.md:11) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/geo/README.md:8) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| rules.md matches bom, which decision adr:0006 rejected or deferred (contracts/limits/rules.md:16) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/partitions/README.md:25) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/records/README.md:18) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/sites/README.md:8) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches access, which decision adr:0006 rejected or deferred (contracts/sources/README.md:26) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/sources/README.md:61) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/sync/manifest/v1/README.md:32) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| rules.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/sync/manifest/v1/rules.md:43) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies | check |
| README.md matches gfs, which decision adr:0006 rejected or deferred (contracts/sync/planner/v1/README.md:67) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/tables/README.md:49) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| README.md matches issued_time, which decision adr:0016 rejected or deferred (contracts/tides/README.md:8) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| architecture.md matches ios, which decision adr:0024 rejected or deferred (docs/architecture.md:108) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| architecture.md matches mvp, which decision adr:0025 rejected or deferred (docs/architecture.md:108) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded |  |
| architecture.md matches mfd, which decision adr:0007 rejected or deferred (docs/architecture.md:10) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| architecture.md matches access, which decision adr:0006 rejected or deferred (docs/architecture.md:163) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| index.md matches mfd, which decision adr:0007 rejected or deferred (docs/index.md:126) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| index.md matches dagster, which decision adr:0012 rejected or deferred (docs/index.md:166) | noise | The docs index describes the decision file layout; it does not propose using the rejected tool |  |
| index.md matches dagster, which decision adr:0017 rejected or deferred (docs/index.md:166) | noise | The docs index describes the decision file layout; it does not propose using the rejected tool |  |
| index.md matches postgresql, which decision adr:0021 rejected or deferred (docs/index.md:166) | noise | The docs index text shows a decision format example; not a proposal to use the database |  |
| index.md matches adr-0010, which decision adr:0025 rejected or deferred (docs/index.md:27) | noise | The line says ADR-0010 was superseded; it follows the decision, it does not go against it |  |
| index.md matches mvp, which decision adr:0025 rejected or deferred (docs/index.md:27) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded | check |
| data-source-status.md matches bureau, which decision adr:0037 rejected or deferred (docs/notes/data-source-status.md:21) | noise | Records that the Bureau feed was dropped; consistent with the decision |  |
| data-source-status.md matches nci, which decision adr:0037 rejected or deferred (docs/notes/data-source-status.md:21) | noise | Records that the NCI archive was dropped; consistent with the decision |  |
| data-source-status.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/data-source-status.md:22) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| data-source-status.md matches access, which decision adr:0006 rejected or deferred (docs/notes/data-source-status.md:23) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| data-source-status.md matches access-g, which decision adr:0037 rejected or deferred (docs/notes/data-source-status.md:23) | noise | The line records that ACCESS-G was dropped, which is what the decision says; it agrees with it |  |
| data-source-status.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/data-source-status.md:23) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| data-source-status.md matches dpi, which decision adr:0037 rejected or deferred (docs/notes/data-source-status.md:28) | noise | Names the NSW DPI sites table; unrelated to the decision keyword "dpi" (image resolution) |  |
| data-source-status.md matches pdf, which decision adr:0037 rejected or deferred (docs/notes/data-source-status.md:82) | noise | Describes the tide PDF source; consistent with the decision not to scrape |  |
| defaults-taken-for-the-owner.md matches mfd, which decision adr:0007 rejected or deferred (docs/notes/defaults-taken-for-the-owner.md:22) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| defaults-taken-for-the-owner.md matches issued_time, which decision adr:0016 rejected or deferred (docs/notes/defaults-taken-for-the-owner.md:46) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| defaults-taken-for-the-owner.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/defaults-taken-for-the-owner.md:47) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| defaults-taken-for-the-owner.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/defaults-taken-for-the-owner.md:63) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| defaults-taken-for-the-owner.md matches tcp, which decision adr:0004 rejected or deferred (docs/notes/defaults-taken-for-the-owner.md:92) | noise | A network-profile detail in a defaults note; not a transport choice | check |
| plumb-and-these-documents.md matches dagster, which decision adr:0017 rejected or deferred (docs/notes/plumb-and-these-documents.md:40) | noise | The docs index describes the decision file layout; it does not propose using the rejected tool |  |
| plumb-and-these-documents.md matches adr-0010, which decision adr:0025 rejected or deferred (docs/notes/plumb-and-these-documents.md:58) | noise | The line says ADR-0010 was superseded; it follows the decision, it does not go against it |  |
| plumb-and-these-documents.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/plumb-and-these-documents.md:64) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| real-data-copernicus-check.md matches png, which decision adr:0003 rejected or deferred (docs/notes/real-data-copernicus-check.md:180) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| real-data-copernicus-check.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/real-data-copernicus-check.md:313) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| real-data-copernicus-check.md matches access, which decision adr:0006 rejected or deferred (docs/notes/real-data-copernicus-check.md:317) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| real-data-copernicus-check.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/real-data-copernicus-check.md:317) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| reorganisation.md matches gap-filler, which decision adr:0005 rejected or deferred (docs/notes/reorganisation.md:24) | noise | Cites the SST blend decision (ADR-0005) as the reason; it follows it |  |
| reorganisation.md matches png, which decision adr:0003 rejected or deferred (docs/notes/reorganisation.md:52) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| roaming-senior-handover-2026-11-28.md matches mfd, which decision adr:0007 rejected or deferred (docs/notes/roaming-senior-handover-2026-11-28.md:7) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| roaming-senior-handover-2026-11-28.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/roaming-senior-handover-2026-11-28.md:83) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| run-log-of-the-first-conductor.md matches access-g, which decision adr:0037 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:122) | noise | The line records that ACCESS-G was dropped, which is what the decision says; it agrees with it |  |
| run-log-of-the-first-conductor.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:122) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision | check |
| run-log-of-the-first-conductor.md matches bureau, which decision adr:0037 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:122) | noise | Records that the Bureau feed was dropped; consistent with the decision |  |
| run-log-of-the-first-conductor.md matches nci, which decision adr:0037 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:122) | noise | Records that the NCI archive was dropped; consistent with the decision |  |
| run-log-of-the-first-conductor.md matches pdf, which decision adr:0037 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:122) | noise | Describes the tide PDF source; consistent with the decision not to scrape |  |
| run-log-of-the-first-conductor.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:127) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| run-log-of-the-first-conductor.md matches mfd, which decision adr:0007 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:13) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| run-log-of-the-first-conductor.md matches mvp, which decision adr:0025 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:17) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded |  |
| run-log-of-the-first-conductor.md matches ios, which decision adr:0024 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:21) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| run-log-of-the-first-conductor.md matches adr-0010, which decision adr:0025 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:23) | noise | The line says ADR-0010 was superseded; it follows the decision, it does not go against it |  |
| run-log-of-the-first-conductor.md matches access, which decision adr:0006 rejected or deferred (docs/notes/run-log-of-the-first-conductor.md:89) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| session-dump-2026-11-29-map-look-and-planner.md matches dpi, which decision adr:0037 rejected or deferred (docs/notes/session-dump-2026-11-29-map-look-and-planner.md:18) | noise | Names the NSW DPI sites table; unrelated to the decision keyword "dpi" (image resolution) |  |
| token-steward-cost-review.md matches png, which decision adr:0003 rejected or deferred (docs/notes/token-steward-cost-review.md:143) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| token-steward-cost-review.md matches mvp, which decision adr:0025 rejected or deferred (docs/notes/token-steward-cost-review.md:43) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded |  |
| what-the-first-conductor-knew.md matches mvp, which decision adr:0025 rejected or deferred (docs/notes/what-the-first-conductor-knew.md:15) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded | check |
| what-the-first-conductor-knew.md matches access, which decision adr:0006 rejected or deferred (docs/notes/what-the-first-conductor-knew.md:37) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| what-the-first-conductor-knew.md matches bom, which decision adr:0006 rejected or deferred (docs/notes/what-the-first-conductor-knew.md:37) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| what-the-first-conductor-knew.md matches gfs, which decision adr:0006 rejected or deferred (docs/notes/what-the-first-conductor-knew.md:37) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| what-the-first-conductor-knew.md matches mfd, which decision adr:0007 rejected or deferred (docs/notes/what-the-first-conductor-knew.md:9) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| contracts.md matches ios, which decision adr:0024 rejected or deferred (docs/specs/contracts.md:56) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| contracts.md matches issued_time, which decision adr:0016 rejected or deferred (docs/specs/contracts.md:61) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| data-checks.md matches issued_time, which decision adr:0016 rejected or deferred (docs/specs/data-checks.md:46) | noise | The keyword is the name of a data field used everywhere; the decision it points to is about that field being present, which the line satisfies |  |
| data-sources.md matches bom, which decision adr:0006 rejected or deferred (docs/specs/data-sources.md:25) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| data-sources.md matches gfs, which decision adr:0006 rejected or deferred (docs/specs/data-sources.md:25) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| device-and-box.md matches mfd, which decision adr:0007 rejected or deferred (docs/specs/device-and-box.md:10) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| device-and-box.md matches ios, which decision adr:0024 rejected or deferred (docs/specs/device-and-box.md:30) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| device-and-box.md matches access, which decision adr:0006 rejected or deferred (docs/specs/device-and-box.md:79) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| gap-free-sst.md matches gap-filler, which decision adr:0005 rejected or deferred (docs/specs/gap-free-sst.md:12) | noise | Cites the SST blend decision (ADR-0005) as the reason; it follows it | check |
| sync-layers.md matches ios, which decision adr:0024 rejected or deferred (docs/specs/sync-layers.md:10) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| sync-layers.md matches gfs, which decision adr:0006 rejected or deferred (docs/specs/sync-layers.md:196) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| synthetic-ocean.md matches access, which decision adr:0006 rejected or deferred (docs/specs/synthetic-ocean.md:104) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| synthetic-ocean.md matches bom, which decision adr:0006 rejected or deferred (docs/specs/synthetic-ocean.md:134) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| synthetic-ocean.md matches mfd, which decision adr:0007 rejected or deferred (docs/specs/synthetic-ocean.md:187) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| synthetic-ocean.md matches gfs, which decision adr:0006 rejected or deferred (docs/specs/synthetic-ocean.md:89) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| weather-view.md matches gfs, which decision adr:0006 rejected or deferred (docs/specs/weather-view.md:81) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| weather-view.md matches bom, which decision adr:0006 rejected or deferred (docs/specs/weather-view.md:90) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| e10-23.md matches mfd, which decision adr:0007 rejected or deferred (handoffs/e10-23.md:8) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| e10-24.md matches mfd, which decision adr:0007 rejected or deferred (handoffs/e10-24.md:6) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| e12-11.md matches mfd, which decision adr:0007 rejected or deferred (handoffs/e12-11.md:6) | noise | "mfd" is the project name; the line is not about the rejected option |  |
| e13-13.md matches png, which decision adr:0003 rejected or deferred (handoffs/e13-13.md:6) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| e1b-00.md matches access, which decision adr:0006 rejected or deferred (handoffs/e1b-00.md:6) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it | check |
| e1b-01.md matches access, which decision adr:0006 rejected or deferred (handoffs/e1b-01.md:40) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| e1b-02.md matches access, which decision adr:0006 rejected or deferred (handoffs/e1b-02.md:7) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| e1b-04.md matches access, which decision adr:0006 rejected or deferred (handoffs/e1b-04.md:13) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| e1b-04.md matches bom, which decision adr:0006 rejected or deferred (handoffs/e1b-04.md:13) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| e1b-07.md matches bom, which decision adr:0006 rejected or deferred (handoffs/e1b-07.md:12) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision |  |
| e2-16.md matches gfs, which decision adr:0006 rejected or deferred (handoffs/e2-16.md:7) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| e3-09.md matches access, which decision adr:0006 rejected or deferred (handoffs/e3-09.md:18) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| e3-12.md matches access, which decision adr:0006 rejected or deferred (handoffs/e3-12.md:7) | noise | "access" is an ordinary word (access to data, device access); ADR-0006 is about the wind model, so this line does not reopen it |  |
| e3-15.md matches gfs, which decision adr:0006 rejected or deferred (handoffs/e3-15.md:1) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| e4-23.md matches png, which decision adr:0003 rejected or deferred (handoffs/e4-23.md:1) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| e5-20.md matches dpi, which decision adr:0037 rejected or deferred (handoffs/e5-20.md:1) | noise | Names the NSW DPI sites table; unrelated to the decision keyword "dpi" (image resolution) |  |
| e6-11.md matches bias-corrected, which decision adr:0006 rejected or deferred (handoffs/e6-11.md:6) | noise | A technical word in a handoff; it has nothing to do with the wind-model decision |  |
| e8-18.md matches ios, which decision adr:0024 rejected or deferred (handoffs/e8-18.md:9) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this | check |
| e9-17.md matches mvp, which decision adr:0025 rejected or deferred (handoffs/e9-17.md:7) | noise | Mentions the MVP plan in a history log or index that already knows ADR-0010 was superseded |  |
| t-116.md matches png, which decision adr:0003 rejected or deferred (handoffs/t-116.md:6) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| t-129.md matches png, which decision adr:0003 rejected or deferred (handoffs/t-129.md:7) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| t-142.md matches png, which decision adr:0003 rejected or deferred (handoffs/t-142.md:15) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| t-55.md matches gap-filler, which decision adr:0005 rejected or deferred (handoffs/t-55.md:23) | noise | Cites the SST blend decision (ADR-0005) as the reason; it follows it |  |
| t-67.md matches access-g, which decision adr:0037 rejected or deferred (handoffs/t-67.md:1) | noise | The line records that ACCESS-G was dropped, which is what the decision says; it agrees with it |  |
| t-73.md matches png, which decision adr:0003 rejected or deferred (handoffs/t-73.md:15) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |
| t-75.md matches dpi, which decision adr:0037 rejected or deferred (handoffs/t-75.md:1) | noise | Names the NSW DPI sites table; unrelated to the decision keyword "dpi" (image resolution) |  |
| t-77.md matches access-g, which decision adr:0037 rejected or deferred (handoffs/t-77.md:6) | noise | The line records that ACCESS-G was dropped, which is what the decision says; it agrees with it |  |
| dpi_sites.py matches dpi, which decision adr:0037 rejected or deferred (ingest/dpi_sites.py:35) | noise | Names the NSW DPI sites table; unrelated to the decision keyword "dpi" (image resolution) |  |
| opendap.py matches dap, which decision adr:0033 rejected or deferred (synth/server/protocols/opendap.py:45) | noise | The code names a protocol table; the keyword matches an unrelated variable |  |
| README.md matches pdf, which decision adr:0037 rejected or deferred (tests/fixtures/bom_tides/README.md:8) | noise | Describes the tide PDF source; consistent with the decision not to scrape |  |
| README.md matches bom, which decision adr:0006 rejected or deferred (tests/fixtures/bom_tides/real/README.md:1) | noise | Mentions the Bureau as a data source or notes it was dropped; consistent with the decision | check |
| README.md matches gfs, which decision adr:0006 rejected or deferred (tests/fixtures/open_meteo/real/README.md:8) | noise | GFS is kept for model compare; the line agrees with ADR-0006 (ECMWF default) rather than reopening it |  |
| standalone.ts matches ios, which decision adr:0024 rejected or deferred (web/src/app/standalone.ts:18) | noise | Describes iOS as a web-app client or cites the standalone check; the decision is about native iOS later, not this |  |
| controller.ts matches png, which decision adr:0003 rejected or deferred (web/src/map/view/controller.ts:77) | noise | A PNG file or PNG frames mentioned in passing; the decision (ADR-0003) is about data frame encoding, not screenshots |  |

### instructions.absolute_unscoped (4)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| CLAUDE.md line 108 gives an always or never rule with no limits (CLAUDE.md:108) | noise | "Never hard-code" colours and sizes is meant to hold everywhere; absolute on purpose and harmless | check |
| CLAUDE.md line 144 gives an always or never rule with no limits (CLAUDE.md:144) | wrong | The rule belongs to "If you need a file outside the ticket's scope"; it is scoped | check |
| CLAUDE.md line 17 gives an always or never rule with no limits (CLAUDE.md:17) | wrong | The rule sits under "When fetching real data"; it is scoped | check |
| CLAUDE.md line 75 gives an always or never rule with no limits (CLAUDE.md:75) | wrong | The rule sits under "When reading stored data"; it is scoped | check |

### instructions.agent_written_unreviewed (1)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| CLAUDE.md has 18 rules written by an AI agent that nobody has reviewed (CLAUDE.md:30) | real | True: 18 lines were written by an agent and not read by a person; low consequence but a fair prompt | check |

### instructions.not_built_yet (1)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| CLAUDE.md names 2 files that are not in the repository yet (CLAUDE.md:18) | noise | CLAUDE.md says "before those exist" for data/raw; the files are planned and the text already says so | check |

### integrity.broken_link (2)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| build-auditor-brief.md links to a file that doesn't exist: docs/plans/marathon-log.md (docs/plans/build-auditor-brief.md:25) | wrong | The file is on disk and kept out of git on purpose (.git/info/exclude); the link works for people with the repository |  |
| conductor-handover.md links to a file that doesn't exist: docs/plans/marathon-log.md (docs/plans/conductor-handover.md:14) | wrong | The file is on disk and kept out of git on purpose (.git/info/exclude); the link works for people with the repository |  |

### integrity.missing_reference (10)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| plumb-and-these-documents.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/notes/plumb-and-these-documents.md:65) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| real-data-copernicus-check.md mentions a file that was deleted: tests/fixtures/imos_himawari/real (docs/notes/real-data-copernicus-check.md:180) | noise | A handoff or note recording history about a file that was later replaced; true but nobody acts on it | check |
| run-log-of-the-first-conductor.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/notes/run-log-of-the-first-conductor.md:9) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| token-steward-cost-review.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/notes/token-steward-cost-review.md:122) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| what-the-first-conductor-knew.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/notes/what-the-first-conductor-knew.md:86) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| conductor-handover-3.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/plans/conductor-handover-3.md:3) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| conductor-handover.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/plans/conductor-handover.md:14) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| marathon-brief.md mentions a file that was deleted: docs/plans/marathon-log.md (docs/plans/marathon-brief.md:153) | wrong | marathon-log.md is on disk, kept out of git on purpose; it was not deleted |  |
| marathon-brief.md mentions a file that was deleted: docs/specs/mvp-scope.md (docs/plans/marathon-brief.md:71) | real | mvp-scope.md really was deleted and the current brief still mentions it | check |
| e1b-02.md mentions a file that was deleted: contracts/sources/imos_himawari.format.yaml (handoffs/e1b-02.md:6) | noise | A handoff or note recording history about a file that was later replaced; true but nobody acts on it | check |

### orphan.no_inbound (154)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| e0-01.md isn't linked from anywhere (handoffs/e0-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e0-02.md isn't linked from anywhere (handoffs/e0-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e0-03.md isn't linked from anywhere (handoffs/e0-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e0-08.md isn't linked from anywhere (handoffs/e0-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e0-09.md isn't linked from anywhere (handoffs/e0-09.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e0-10.md isn't linked from anywhere (handoffs/e0-10.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-17.md isn't linked from anywhere (handoffs/e1-17.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-19.md isn't linked from anywhere (handoffs/e1-19.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-20.md isn't linked from anywhere (handoffs/e1-20.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-21a.md isn't linked from anywhere (handoffs/e1-21a.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-21b.md isn't linked from anywhere (handoffs/e1-21b.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-21c.md isn't linked from anywhere (handoffs/e1-21c.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-22.md isn't linked from anywhere (handoffs/e1-22.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1-22a.md isn't linked from anywhere (handoffs/e1-22a.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e10-02.md isn't linked from anywhere (handoffs/e10-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-03.md isn't linked from anywhere (handoffs/e10-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-10.md isn't linked from anywhere (handoffs/e10-10.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-14.md isn't linked from anywhere (handoffs/e10-14.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-15.md isn't linked from anywhere (handoffs/e10-15.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-20.md isn't linked from anywhere (handoffs/e10-20.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e10-22.md isn't linked from anywhere (handoffs/e10-22.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-01.md isn't linked from anywhere (handoffs/e12-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-02.md isn't linked from anywhere (handoffs/e12-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-03.md isn't linked from anywhere (handoffs/e12-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-04.md isn't linked from anywhere (handoffs/e12-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-05.md isn't linked from anywhere (handoffs/e12-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-06.md isn't linked from anywhere (handoffs/e12-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e12-07.md isn't linked from anywhere (handoffs/e12-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-09.md isn't linked from anywhere (handoffs/e12-09.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-12.md isn't linked from anywhere (handoffs/e12-12.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-18.md isn't linked from anywhere (handoffs/e12-18.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-19.md isn't linked from anywhere (handoffs/e12-19.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-23.md isn't linked from anywhere (handoffs/e12-23.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e12-33.md isn't linked from anywhere (handoffs/e12-33.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-01.md isn't linked from anywhere (handoffs/e13-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-02.md isn't linked from anywhere (handoffs/e13-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-03.md isn't linked from anywhere (handoffs/e13-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-04.md isn't linked from anywhere (handoffs/e13-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-06.md isn't linked from anywhere (handoffs/e13-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-07.md isn't linked from anywhere (handoffs/e13-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e13-08.md isn't linked from anywhere (handoffs/e13-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-09.md isn't linked from anywhere (handoffs/e13-09.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e13-10.md isn't linked from anywhere (handoffs/e13-10.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e14-03.md isn't linked from anywhere (handoffs/e14-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e14-05.md isn't linked from anywhere (handoffs/e14-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e14-06.md isn't linked from anywhere (handoffs/e14-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e15-01.md isn't linked from anywhere (handoffs/e15-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e15-02.md isn't linked from anywhere (handoffs/e15-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-01.md isn't linked from anywhere (handoffs/e1b-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-02.md isn't linked from anywhere (handoffs/e1b-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-03.md isn't linked from anywhere (handoffs/e1b-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-04.md isn't linked from anywhere (handoffs/e1b-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-05.md isn't linked from anywhere (handoffs/e1b-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e1b-06.md isn't linked from anywhere (handoffs/e1b-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e1b-07.md isn't linked from anywhere (handoffs/e1b-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-05.md isn't linked from anywhere (handoffs/e2-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-07.md isn't linked from anywhere (handoffs/e2-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-08.md isn't linked from anywhere (handoffs/e2-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-11.md isn't linked from anywhere (handoffs/e2-11.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-12.md isn't linked from anywhere (handoffs/e2-12.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-15.md isn't linked from anywhere (handoffs/e2-15.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e2-17.md isn't linked from anywhere (handoffs/e2-17.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-05.md isn't linked from anywhere (handoffs/e3-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-06.md isn't linked from anywhere (handoffs/e3-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-07.md isn't linked from anywhere (handoffs/e3-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-08.md isn't linked from anywhere (handoffs/e3-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e3-10.md isn't linked from anywhere (handoffs/e3-10.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-11.md isn't linked from anywhere (handoffs/e3-11.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e3-20.md isn't linked from anywhere (handoffs/e3-20.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-02.md isn't linked from anywhere (handoffs/e4-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-03.md isn't linked from anywhere (handoffs/e4-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-04.md isn't linked from anywhere (handoffs/e4-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-05.md isn't linked from anywhere (handoffs/e4-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-08.md isn't linked from anywhere (handoffs/e4-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-09.md isn't linked from anywhere (handoffs/e4-09.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-10.md isn't linked from anywhere (handoffs/e4-10.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-16.md isn't linked from anywhere (handoffs/e4-16.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-20.md isn't linked from anywhere (handoffs/e4-20.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e4-29.md isn't linked from anywhere (handoffs/e4-29.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e5-01.md isn't linked from anywhere (handoffs/e5-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e5-02.md isn't linked from anywhere (handoffs/e5-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e5-03.md isn't linked from anywhere (handoffs/e5-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-02.md isn't linked from anywhere (handoffs/e6-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-07.md isn't linked from anywhere (handoffs/e6-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-13.md isn't linked from anywhere (handoffs/e6-13.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-14.md isn't linked from anywhere (handoffs/e6-14.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-16.md isn't linked from anywhere (handoffs/e6-16.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e6-17.md isn't linked from anywhere (handoffs/e6-17.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e7-02.md isn't linked from anywhere (handoffs/e7-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e7-04.md isn't linked from anywhere (handoffs/e7-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e7-05.md isn't linked from anywhere (handoffs/e7-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e7-12.md isn't linked from anywhere (handoffs/e7-12.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e7-13.md isn't linked from anywhere (handoffs/e7-13.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e7-14.md isn't linked from anywhere (handoffs/e7-14.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-01.md isn't linked from anywhere (handoffs/e8-01.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-02.md isn't linked from anywhere (handoffs/e8-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-03.md isn't linked from anywhere (handoffs/e8-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-04.md isn't linked from anywhere (handoffs/e8-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-05.md isn't linked from anywhere (handoffs/e8-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-07.md isn't linked from anywhere (handoffs/e8-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-08.md isn't linked from anywhere (handoffs/e8-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-12.md isn't linked from anywhere (handoffs/e8-12.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e8-17.md isn't linked from anywhere (handoffs/e8-17.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-02.md isn't linked from anywhere (handoffs/e9-02.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-03.md isn't linked from anywhere (handoffs/e9-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| e9-05.md isn't linked from anywhere (handoffs/e9-05.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-06.md isn't linked from anywhere (handoffs/e9-06.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-07.md isn't linked from anywhere (handoffs/e9-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-08.md isn't linked from anywhere (handoffs/e9-08.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-16.md isn't linked from anywhere (handoffs/e9-16.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-18.md isn't linked from anywhere (handoffs/e9-18.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-19.md isn't linked from anywhere (handoffs/e9-19.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-23.md isn't linked from anywhere (handoffs/e9-23.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-25.md isn't linked from anywhere (handoffs/e9-25.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-27.md isn't linked from anywhere (handoffs/e9-27.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-28.md isn't linked from anywhere (handoffs/e9-28.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-29.md isn't linked from anywhere (handoffs/e9-29.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| e9-31.md isn't linked from anywhere (handoffs/e9-31.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| fix-04.md isn't linked from anywhere (handoffs/fix-04.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| fix-07.md isn't linked from anywhere (handoffs/fix-07.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| fix-15.md isn't linked from anywhere (handoffs/fix-15.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| fix-16.md isn't linked from anywhere (handoffs/fix-16.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| fix-17.md isn't linked from anywhere (handoffs/fix-17.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| fix-23.md isn't linked from anywhere (handoffs/fix-23.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-03.md isn't linked from anywhere (handoffs/t-03.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-103.md isn't linked from anywhere (handoffs/t-103.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-115.md isn't linked from anywhere (handoffs/t-115.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-119.md isn't linked from anywhere (handoffs/t-119.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-128.md isn't linked from anywhere (handoffs/t-128.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-13.md isn't linked from anywhere (handoffs/t-13.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-133.md isn't linked from anywhere (handoffs/t-133.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| t-15.md isn't linked from anywhere (handoffs/t-15.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-18.md isn't linked from anywhere (handoffs/t-18.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-25.md isn't linked from anywhere (handoffs/t-25.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-26.md isn't linked from anywhere (handoffs/t-26.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-28.md isn't linked from anywhere (handoffs/t-28.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-34.md isn't linked from anywhere (handoffs/t-34.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-36.md isn't linked from anywhere (handoffs/t-36.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-37.md isn't linked from anywhere (handoffs/t-37.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-38.md isn't linked from anywhere (handoffs/t-38.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-40.md isn't linked from anywhere (handoffs/t-40.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-41.md isn't linked from anywhere (handoffs/t-41.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-45.md isn't linked from anywhere (handoffs/t-45.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-54.md isn't linked from anywhere (handoffs/t-54.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state | check |
| t-60.md isn't linked from anywhere (handoffs/t-60.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-62.md isn't linked from anywhere (handoffs/t-62.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-76.md isn't linked from anywhere (handoffs/t-76.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-83.md isn't linked from anywhere (handoffs/t-83.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-84.md isn't linked from anywhere (handoffs/t-84.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-86.md isn't linked from anywhere (handoffs/t-86.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-87.md isn't linked from anywhere (handoffs/t-87.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-88.md isn't linked from anywhere (handoffs/t-88.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-91.md isn't linked from anywhere (handoffs/t-91.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |
| t-96.md isn't linked from anywhere (handoffs/t-96.md:0) | noise | A handoff log is written to be read by the next agent, never linked from the docs; "not linked" is its normal state |  |

### orphan.unreachable (155)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| rules.md is hard to find from the README (contracts/sync/manifest/v1/rules.md:0) | noise | The folder README links to it; it is a detail page of a contract, not lost |  |
| e0-01.md is hard to find from the README (handoffs/e0-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e0-02.md is hard to find from the README (handoffs/e0-02.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e0-03.md is hard to find from the README (handoffs/e0-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e0-08.md is hard to find from the README (handoffs/e0-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e0-09.md is hard to find from the README (handoffs/e0-09.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e0-10.md is hard to find from the README (handoffs/e0-10.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-17.md is hard to find from the README (handoffs/e1-17.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-19.md is hard to find from the README (handoffs/e1-19.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-20.md is hard to find from the README (handoffs/e1-20.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-21a.md is hard to find from the README (handoffs/e1-21a.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-21b.md is hard to find from the README (handoffs/e1-21b.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-21c.md is hard to find from the README (handoffs/e1-21c.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-22.md is hard to find from the README (handoffs/e1-22.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1-22a.md is hard to find from the README (handoffs/e1-22a.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-02.md is hard to find from the README (handoffs/e10-02.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e10-03.md is hard to find from the README (handoffs/e10-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-10.md is hard to find from the README (handoffs/e10-10.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-14.md is hard to find from the README (handoffs/e10-14.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-15.md is hard to find from the README (handoffs/e10-15.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-20.md is hard to find from the README (handoffs/e10-20.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e10-22.md is hard to find from the README (handoffs/e10-22.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-01.md is hard to find from the README (handoffs/e12-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-02.md is hard to find from the README (handoffs/e12-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-03.md is hard to find from the README (handoffs/e12-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-04.md is hard to find from the README (handoffs/e12-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-05.md is hard to find from the README (handoffs/e12-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-06.md is hard to find from the README (handoffs/e12-06.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-07.md is hard to find from the README (handoffs/e12-07.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e12-09.md is hard to find from the README (handoffs/e12-09.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-12.md is hard to find from the README (handoffs/e12-12.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-18.md is hard to find from the README (handoffs/e12-18.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-19.md is hard to find from the README (handoffs/e12-19.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-23.md is hard to find from the README (handoffs/e12-23.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e12-33.md is hard to find from the README (handoffs/e12-33.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-01.md is hard to find from the README (handoffs/e13-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-02.md is hard to find from the README (handoffs/e13-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-03.md is hard to find from the README (handoffs/e13-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-04.md is hard to find from the README (handoffs/e13-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-06.md is hard to find from the README (handoffs/e13-06.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-07.md is hard to find from the README (handoffs/e13-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-08.md is hard to find from the README (handoffs/e13-08.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e13-09.md is hard to find from the README (handoffs/e13-09.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e13-10.md is hard to find from the README (handoffs/e13-10.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e14-03.md is hard to find from the README (handoffs/e14-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e14-05.md is hard to find from the README (handoffs/e14-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e14-06.md is hard to find from the README (handoffs/e14-06.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e15-01.md is hard to find from the README (handoffs/e15-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e15-02.md is hard to find from the README (handoffs/e15-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-01.md is hard to find from the README (handoffs/e1b-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-02.md is hard to find from the README (handoffs/e1b-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-03.md is hard to find from the README (handoffs/e1b-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-04.md is hard to find from the README (handoffs/e1b-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-05.md is hard to find from the README (handoffs/e1b-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e1b-06.md is hard to find from the README (handoffs/e1b-06.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e1b-07.md is hard to find from the README (handoffs/e1b-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-05.md is hard to find from the README (handoffs/e2-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-07.md is hard to find from the README (handoffs/e2-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-08.md is hard to find from the README (handoffs/e2-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-11.md is hard to find from the README (handoffs/e2-11.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-12.md is hard to find from the README (handoffs/e2-12.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-15.md is hard to find from the README (handoffs/e2-15.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e2-17.md is hard to find from the README (handoffs/e2-17.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-05.md is hard to find from the README (handoffs/e3-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-06.md is hard to find from the README (handoffs/e3-06.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-07.md is hard to find from the README (handoffs/e3-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-08.md is hard to find from the README (handoffs/e3-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-10.md is hard to find from the README (handoffs/e3-10.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e3-11.md is hard to find from the README (handoffs/e3-11.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e3-20.md is hard to find from the README (handoffs/e3-20.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-02.md is hard to find from the README (handoffs/e4-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-03.md is hard to find from the README (handoffs/e4-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-04.md is hard to find from the README (handoffs/e4-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-05.md is hard to find from the README (handoffs/e4-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-08.md is hard to find from the README (handoffs/e4-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-09.md is hard to find from the README (handoffs/e4-09.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-10.md is hard to find from the README (handoffs/e4-10.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-16.md is hard to find from the README (handoffs/e4-16.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-20.md is hard to find from the README (handoffs/e4-20.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e4-29.md is hard to find from the README (handoffs/e4-29.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e5-01.md is hard to find from the README (handoffs/e5-01.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e5-02.md is hard to find from the README (handoffs/e5-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e5-03.md is hard to find from the README (handoffs/e5-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-02.md is hard to find from the README (handoffs/e6-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-07.md is hard to find from the README (handoffs/e6-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-13.md is hard to find from the README (handoffs/e6-13.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-14.md is hard to find from the README (handoffs/e6-14.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-16.md is hard to find from the README (handoffs/e6-16.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e6-17.md is hard to find from the README (handoffs/e6-17.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e7-02.md is hard to find from the README (handoffs/e7-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e7-04.md is hard to find from the README (handoffs/e7-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e7-05.md is hard to find from the README (handoffs/e7-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e7-12.md is hard to find from the README (handoffs/e7-12.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e7-13.md is hard to find from the README (handoffs/e7-13.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e7-14.md is hard to find from the README (handoffs/e7-14.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-01.md is hard to find from the README (handoffs/e8-01.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-02.md is hard to find from the README (handoffs/e8-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-03.md is hard to find from the README (handoffs/e8-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-04.md is hard to find from the README (handoffs/e8-04.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-05.md is hard to find from the README (handoffs/e8-05.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-07.md is hard to find from the README (handoffs/e8-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-08.md is hard to find from the README (handoffs/e8-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-12.md is hard to find from the README (handoffs/e8-12.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e8-17.md is hard to find from the README (handoffs/e8-17.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-02.md is hard to find from the README (handoffs/e9-02.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-03.md is hard to find from the README (handoffs/e9-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-05.md is hard to find from the README (handoffs/e9-05.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| e9-06.md is hard to find from the README (handoffs/e9-06.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-07.md is hard to find from the README (handoffs/e9-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-08.md is hard to find from the README (handoffs/e9-08.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-16.md is hard to find from the README (handoffs/e9-16.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-18.md is hard to find from the README (handoffs/e9-18.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-19.md is hard to find from the README (handoffs/e9-19.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-23.md is hard to find from the README (handoffs/e9-23.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-25.md is hard to find from the README (handoffs/e9-25.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-27.md is hard to find from the README (handoffs/e9-27.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-28.md is hard to find from the README (handoffs/e9-28.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-29.md is hard to find from the README (handoffs/e9-29.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| e9-31.md is hard to find from the README (handoffs/e9-31.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| fix-04.md is hard to find from the README (handoffs/fix-04.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| fix-07.md is hard to find from the README (handoffs/fix-07.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| fix-15.md is hard to find from the README (handoffs/fix-15.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| fix-16.md is hard to find from the README (handoffs/fix-16.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| fix-17.md is hard to find from the README (handoffs/fix-17.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| fix-23.md is hard to find from the README (handoffs/fix-23.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-03.md is hard to find from the README (handoffs/t-03.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-103.md is hard to find from the README (handoffs/t-103.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-115.md is hard to find from the README (handoffs/t-115.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-119.md is hard to find from the README (handoffs/t-119.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-128.md is hard to find from the README (handoffs/t-128.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-13.md is hard to find from the README (handoffs/t-13.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-133.md is hard to find from the README (handoffs/t-133.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-15.md is hard to find from the README (handoffs/t-15.md:0) | noise | A handoff log is not meant to be reached from the README | check |
| t-18.md is hard to find from the README (handoffs/t-18.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-25.md is hard to find from the README (handoffs/t-25.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-26.md is hard to find from the README (handoffs/t-26.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-28.md is hard to find from the README (handoffs/t-28.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-34.md is hard to find from the README (handoffs/t-34.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-36.md is hard to find from the README (handoffs/t-36.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-37.md is hard to find from the README (handoffs/t-37.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-38.md is hard to find from the README (handoffs/t-38.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-40.md is hard to find from the README (handoffs/t-40.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-41.md is hard to find from the README (handoffs/t-41.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-45.md is hard to find from the README (handoffs/t-45.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-54.md is hard to find from the README (handoffs/t-54.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-60.md is hard to find from the README (handoffs/t-60.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-62.md is hard to find from the README (handoffs/t-62.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-76.md is hard to find from the README (handoffs/t-76.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-83.md is hard to find from the README (handoffs/t-83.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-84.md is hard to find from the README (handoffs/t-84.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-86.md is hard to find from the README (handoffs/t-86.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-87.md is hard to find from the README (handoffs/t-87.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-88.md is hard to find from the README (handoffs/t-88.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-91.md is hard to find from the README (handoffs/t-91.md:0) | noise | A handoff log is not meant to be reached from the README |  |
| t-96.md is hard to find from the README (handoffs/t-96.md:0) | noise | A handoff log is not meant to be reached from the README |  |

### provenance.claim_lost_evidence (2)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| e13-01.md makes a claim the code no longer backs (handoffs/e13-01.md:12) | wrong | The handoff logs what a command printed on the day; a package version is not something code backs, so it is history, not a claim that went stale | check |
| e3-11.md makes a claim the code no longer backs (handoffs/e3-11.md:11) | wrong | The handoff logs what a command printed on the day; a package version is not something code backs, so it is history, not a claim that went stale | check |

### staleness.freshness (5)

| Finding | Label | Reason | PO check |
|---|---|---|---|
| docs/architecture.md may be out of date (docs/architecture.md:129) | wrong | Edited the day before; the finding names no wrong sentence | check |
| docs/plans/marathon-brief.md may be out of date (docs/plans/marathon-brief.md:138) | noise | Counts of changed files without naming one sentence that is wrong; nobody can act on it | check |
| docs/specs/contracts.md may be out of date (docs/specs/contracts.md:91) | noise | Counts of changed files without naming one sentence that is wrong; nobody can act on it | check |
| docs/specs/device-and-box.md may be out of date (docs/specs/device-and-box.md:63) | noise | Counts of changed files without naming one sentence that is wrong; nobody can act on it | check |
| docs/specs/hotspot-rules.md may be out of date (docs/specs/hotspot-rules.md:125) | noise | Counts of changed files without naming one sentence that is wrong; nobody can act on it | check |
