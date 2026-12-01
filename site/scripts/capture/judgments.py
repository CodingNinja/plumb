#!/usr/bin/env python3
"""Records what a person at the example company did in Plumb, through the same calls the app's buttons make.

    python3 judgments.py <socket> <repo id>

1. Verify... on docs/specs/approvals.md: a person confirms the specification against the exact versions of the code
   files it relies on. Plumb keeps who, when, the commit and those versions.
2. On the finding that two documents give different times for the first customer notice: the person confirms it is a
   real problem (the app's "Update the doc" choice), with a note.
"""
import sys

from rpc import Plumbd

sock, repo = sys.argv[1], sys.argv[2]
d = Plumbd(sock)
scope = {"repo_id": repo, "kind": "default"}

docs = {x["path"]: x["doc_uid"] for x in d.call("documents.list", {"scope": scope, "limit": 200})["items"]}
uid = docs["docs/specs/approvals.md"]
sheet = d.call("documents.verification", {"scope": scope, "doc_uid": uid})["proposal"]
d.call("documents.verify", {
    "doc_uid": uid, "commit": sheet["head_commit"],
    "dependency_ids": [x["dependency_id"] for x in sheet["dependencies"] if x["default_checked"]],
    "note": "Read against approvals/policy.py with Farah Haddad before the storm-season change freeze.",
    "_meta": {"repo_id": repo, "idempotency_key": "capture-verify-approvals"},
})
print("verified docs/specs/approvals.md at", sheet["head_commit"][:7])

findings = d.call("findings.list", {"scope": scope, "limit": 200})["findings"]
conflict = [f["finding_id"] for f in findings if f["rule_id"] == "consistency.claim_value_conflict"]
if conflict:
    d.call("findings.setState", {
        "finding_ids": conflict, "state": "confirmed", "extent": "item",
        "reason": "The charter says 15 minutes (ADR-0004). The runbook is wrong; Aditi is correcting it.",
        "_meta": {"repo_id": repo, "idempotency_key": "capture-confirm-notice-conflict"},
    })
    print("confirmed", len(conflict), "finding(s) about the first-notice time")
