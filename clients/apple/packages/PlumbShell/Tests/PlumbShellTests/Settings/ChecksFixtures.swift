import Foundation
import PlumbClient

/// The real answer of `rules.catalog` (the Go service's output for the checks registered when this was written), so the
/// renders and tests show Plumb's own words. Regenerate by calling `rules.Catalog` in backend/internal/service/rules.
enum ChecksFixtures {
    static func catalogue() throws -> RulesCatalogResult {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode(RulesCatalogResult.self, from: Data(json.utf8))
    }

    static func pack(id: String, title: String, summary: String, rules: [CatalogRule] = []) -> RulePack {
        RulePack(id: id, title: title, summary: summary, rules: rules)
    }

    private static let json = #"""
{
  "packs": [
    {
      "id": "core",
      "title": "Plumb's own checks",
      "summary": "The checks that come with Plumb. They look for broken links, out-of-date or conflicting documents and risky instructions for AI agents.",
      "rules": [
        {
          "rule_id": "consistency.doc_divergence",
          "rule_version": 1,
          "label": "Document changed in two places",
          "description": "A document was changed on a branch and on the default branch, so the two copies no longer match.",
          "category": "consistency",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "consistency.toolchain_mismatch",
          "rule_version": 1,
          "label": "Setup names the wrong version",
          "description": "A document names a tool version that differs from what the project's own files require.",
          "category": "consistency",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "consistency.claim_value_conflict",
          "rule_version": 1,
          "label": "Two documents disagree on a fact",
          "description": "Two documents give different values for the same fact, such as a version number or a limit.",
          "category": "consistency",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "decision.tripwire_hit",
          "rule_version": 1,
          "label": "Mention of something a decision ruled out",
          "description": "A document mentions something a decision rejected or put off, a sign the decision may no longer hold.",
          "category": "decision",
          "default_severity": "info",
          "basis": "observed"
        },
        {
          "rule_id": "duplication.exact",
          "rule_version": 1,
          "label": "Exact copy of another file",
          "description": "Two documents say exactly the same thing.",
          "category": "duplication",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "duplication.near",
          "rule_version": 2,
          "label": "Mostly the same as another file",
          "description": "Two documents share most of their text, so one may be changed and the other forgotten.",
          "category": "duplication",
          "default_severity": "medium",
          "basis": "inferred"
        },
        {
          "rule_id": "instructions.agent_written_unreviewed",
          "rule_version": 1,
          "label": "Agent-written instruction nobody reviewed",
          "description": "An AI agent wrote a line in an instruction file and no person has checked it.",
          "category": "instructions",
          "default_severity": "low",
          "basis": "observed",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.absolute_unscoped",
          "rule_version": 1,
          "label": "Always or never rule with no limits",
          "description": "An instruction gives an always-or-never rule with no place, condition or end date.",
          "category": "instructions",
          "default_severity": "low",
          "basis": "observed",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.command_mismatch",
          "rule_version": 1,
          "label": "Command that does not work here",
          "description": "A document tells readers to run a command that does not work in this repository, for example a script or tool that is missing.",
          "category": "instructions",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "instructions.duplicate_drift",
          "rule_version": 1,
          "label": "Copied instructions that now differ",
          "description": "A block of instructions appears in two files and the copies no longer match.",
          "category": "instructions",
          "default_severity": "info",
          "basis": "observed",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.stale_vs_decision",
          "rule_version": 1,
          "label": "Instruction that goes against a later decision",
          "description": "An instruction says one thing, but a decision made later chose another.",
          "category": "instructions",
          "default_severity": "medium",
          "basis": "inferred",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.dead_reference",
          "rule_version": 1,
          "label": "Instruction that points to a missing file",
          "description": "An instruction file mentions a file or folder that no longer exists.",
          "category": "instructions",
          "default_severity": "high",
          "basis": "observed",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.points_to_superseded",
          "rule_version": 1,
          "label": "Instruction that points to a replaced document",
          "description": "An instruction file points to a document that a newer one has replaced.",
          "category": "instructions",
          "default_severity": "high",
          "basis": "inferred",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "instructions.conflict",
          "rule_version": 1,
          "label": "Instructions that contradict each other",
          "description": "Two instruction files give opposite directions about the same thing.",
          "category": "instructions",
          "default_severity": "medium",
          "basis": "inferred",
          "languages": [
            "en"
          ]
        },
        {
          "rule_id": "integrity.broken_link",
          "rule_version": 1,
          "label": "Link to a missing file",
          "description": "A link points to a file that does not exist.",
          "category": "integrity",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "integrity.broken_anchor",
          "rule_version": 1,
          "label": "Link to a missing section",
          "description": "A link points to a heading that is not in the document it names.",
          "category": "integrity",
          "default_severity": "low",
          "basis": "observed"
        },
        {
          "rule_id": "integrity.link_to_renamed",
          "rule_version": 1,
          "label": "Link to a renamed file",
          "description": "A link still uses a file's old name after the file was renamed.",
          "category": "integrity",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "integrity.case_mismatch",
          "rule_version": 1,
          "label": "Link with the wrong capital letters",
          "description": "A link spells a file name with different capital letters than the real file, which works on some computers and not on others.",
          "category": "integrity",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "integrity.missing_reference",
          "rule_version": 1,
          "label": "Mention of a deleted file",
          "description": "A document mentions a file or folder that was deleted.",
          "category": "integrity",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "lifecycle.temporary_never_finalised",
          "rule_version": 1,
          "label": "Forgotten working note",
          "description": "A working note has not changed for a long time and no document links to it.",
          "category": "lifecycle",
          "default_severity": "info",
          "basis": "observed"
        },
        {
          "rule_id": "lifecycle.plan_probably_completed",
          "rule_version": 1,
          "label": "Plan that looks finished",
          "description": "A plan or to-do document has nearly all its tasks ticked off and has not changed for a while.",
          "category": "lifecycle",
          "default_severity": "info",
          "basis": "observed"
        },
        {
          "rule_id": "orphan.no_inbound",
          "rule_version": 1,
          "label": "Document nothing links to",
          "description": "No document, instruction file or code comment links to it, so readers will not find it.",
          "category": "orphan",
          "default_severity": "low",
          "basis": "observed"
        },
        {
          "rule_id": "orphan.unreachable",
          "rule_version": 1,
          "label": "Document that is hard to find",
          "description": "Following links from the README or the docs index takes many steps, or never gets there.",
          "category": "orphan",
          "default_severity": "info",
          "basis": "observed"
        },
        {
          "rule_id": "orphan.island",
          "rule_version": 1,
          "label": "Documents that only link to each other",
          "description": "A group of documents link to each other, but nothing outside the group links in, so readers may never find them.",
          "category": "orphan",
          "default_severity": "info",
          "basis": "observed"
        },
        {
          "rule_id": "provenance.certainty_escalation",
          "rule_version": 1,
          "label": "A guess written up as fact",
          "description": "A document states as fact something another document only suggested.",
          "category": "provenance",
          "default_severity": "medium",
          "basis": "inferred"
        },
        {
          "rule_id": "provenance.claim_lost_evidence",
          "rule_version": 1,
          "label": "Claim the files no longer back",
          "description": "A document makes a claim that used to be backed by the project's files, and that support is gone.",
          "category": "provenance",
          "default_severity": "medium",
          "basis": "observed"
        },
        {
          "rule_id": "provenance.refuted_restated",
          "rule_version": 1,
          "label": "Repeats a statement marked wrong",
          "description": "A document repeats a statement that a person already marked as wrong.",
          "category": "provenance",
          "default_severity": "medium",
          "basis": "inferred"
        },
        {
          "rule_id": "safety.agent_directed_text",
          "rule_version": 1,
          "label": "Text aimed at AI agents",
          "description": "A document contains text addressed to AI agents that could steer what they do.",
          "category": "safety",
          "default_severity": "high",
          "basis": "observed"
        },
        {
          "rule_id": "staleness.freshness",
          "rule_version": 3,
          "label": "Document that may be out of date",
          "description": "A document has not kept up with the files it describes, so it may no longer be true.",
          "category": "staleness",
          "default_severity": "medium",
          "basis": "inferred"
        }
      ]
    }
  ],
  "_meta": {
    "snapshot_id": "rules@1.2.0",
    "generation": 0,
    "indexed_at": "2026-11-27T00:00:00Z",
    "stale": false
  }
}
"""#
}
