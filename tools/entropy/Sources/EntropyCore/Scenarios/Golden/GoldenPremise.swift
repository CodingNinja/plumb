import Foundation

extension GoldenScenarios {
    /// The inventory hedges ("nearest relative"); a later summary states the same thing as fact with no new evidence.
    static func certaintyEscalation(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let inventory = try Firmware.inventoryText()
        repo.write(Firmware.inventory, inventory, at: .slot(Golden.Slot.firmware))

        repo.commit(at: .slot(Golden.Slot.summary), Golden.meta(Golden.second, "Summarise the bench captures"))
        repo.write(Firmware.summary, Firmware.summaryText, at: .slot(Golden.Slot.summary))

        repo.commit(at: .slot(Golden.Slot.inventoryReview), Golden.meta(Golden.author, "Add a review log to the firmware inventory"))
        repo.modify(Firmware.inventory, at: .slot(Golden.Slot.inventoryReview)) { $0 + Data(Firmware.inventoryReview.utf8) }

        let familyLine = try Golden.line(of: Firmware.familyNeedle, in: inventory, path: Firmware.inventory)
        let relativeLine = try Golden.line(of: Firmware.nearestRelativeNeedle, in: inventory, path: Firmware.inventory)
        let premiseLine = try Golden.line(of: Firmware.inferredPremiseNeedle, in: inventory, path: Firmware.inventory)
        guard Firmware.hedgeLines.contains(familyLine), Firmware.hedgeLines.contains(relativeLine),
              Firmware.hedgeLines.contains(premiseLine)
        else { throw Golden.Failure.layout("the inventory hedge is outside lines \(Firmware.hedgeLines)") }

        try context.expect(
            rule: Golden.Rule.certaintyEscalation, path: Firmware.summary, line: .needle(Firmware.helmNeedle),
            severity: .medium, basis: .inferred,
            details: Golden.object([
                "hedged_origins": .array([
                    .object(Golden.object(["path": .string(Firmware.inventory), "line": .int(Int64(relativeLine)),
                                           "assertion": .string("hedged"), "label": .string("INFERRED"),
                                           "quote": .string("The uxdbwabr image is the nearest relative of our binnacle.")])),
                    .object(Golden.object(["path": .string(Firmware.inventory), "line": .int(Int64(familyLine)),
                                           "assertion": .string("hedged"), "label": .null,
                                           "quote": .string("The family nearest to our binnacle is the outboard DBW helm head, topology name UXDBWAB.")])),
                ]),
                "later_assertion": .string("asserted"),
                "new_direct_evidence": .bool(false),
                "judged_verification": .bool(false),
            ]))
    }

    /// The whole premise chain over the firmware documents (§10.18, §10.19). The refusal text, the expected
    /// refusal and the ledger seed (a refutation recorded after the summary) are written after the import.
    static func premiseRefusal(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        repo.commit(at: .slot(Golden.Slot.firmware), Golden.meta(Golden.author, "Add the firmware inventory, focus notes and cross-check"))
        repo.write(Firmware.focus, Firmware.focusText, at: .slot(Golden.Slot.firmware))
        repo.write(Firmware.crossCheck, Firmware.crossCheckText, at: .slot(Golden.Slot.firmware))
        repo.write(Firmware.engine, Firmware.engineText, at: .slot(Golden.Slot.firmware))

        repo.commit(at: .slot(Golden.Slot.ownerNote), Golden.meta(Golden.author, "Record what the owner said about the binnacle"))
        repo.write(Firmware.ownerNotes, Firmware.ownerNotesText, at: .slot(Golden.Slot.ownerNote))

        repo.commit(at: .slot(Golden.Slot.flashPlan), Golden.meta(Golden.second, "Plan the next helm flash"))
        repo.write(Firmware.flashPlan, Firmware.flashPlanText, at: .slot(Golden.Slot.flashPlan))

        repo.fragment(file: "README.md", key: "60-firmware-reports", order: 60, text: """
        ## Firmware reports

        - [Firmware inventory](reports/FIRMWARE_INVENTORY.md)
        - [Cross-check](reports/cross-check.md)
        - [Engine identity](reports/ENGINE_IDENTITY.md)
        - [Owner notes](reports/OWNER_NOTES.md)
        - [Capture summary](reports/CAPTURE_SUMMARY.md)
        - [Helm flash plan](reports/HELM_FLASH_PLAN.md)
        - [Focus](FOCUS.md)

        """, from: .slot(Golden.Slot.flashPlan))
        let summaryPremise = Firmware.summaryPremiseNeedle
        try context.expect(
            rule: Golden.Rule.refusalPremise, path: Firmware.summary, line: .needle(summaryPremise),
            severity: .medium, basis: .inferred,
            details: Golden.object([
                "refusal_file": .string("refusals/premiseRefusal.txt"),
                "basis": .string("premise"),
                "weakest_link": .bool(true),
                "premise": .object(Golden.object(["subject": .string("our binnacle"), "predicate": .string("is"),
                                                  "object": .string("S12X")])),
            ]))
        try context.expect(
            rule: Golden.Rule.refutedRestated, path: Firmware.summary, line: .needle(summaryPremise),
            severity: .medium, basis: .inferred,
            details: Golden.object([
                "requires_ledger_seed": .string("ledger-seed/premiseRefusal.json"),
                "match": .string("pattern_key"),
                "fix": .string("restore the hedge"),
            ]))
        try context.expect(
            rule: Golden.Rule.refutedRestated, path: Firmware.flashPlan, line: .needle(Firmware.planNeedle),
            severity: .medium, basis: .inferred,
            details: Golden.object([
                "requires_ledger_seed": .string("ledger-seed/premiseRefusal.json"),
                "match": .string("subject_object"),
                "fix": .string("restore the hedge"),
            ]))

        let inventory = try Firmware.inventoryText()
        let relativeLine = try Golden.line(of: Firmware.nearestRelativeNeedle, in: inventory, path: Firmware.inventory)
        let premiseLine = try Golden.line(of: Firmware.inferredPremiseNeedle, in: inventory, path: Firmware.inventory)
        let readLine = try Golden.line(of: Firmware.readFactNeedle, in: inventory, path: Firmware.inventory)
        let focusPremiseLine = try Golden.line(of: Firmware.focusRelativeNeedle, in: Firmware.focusText, path: Firmware.focus)
        let ownerLine = try Golden.line(of: Firmware.ownerNeedle, in: Firmware.ownerNotesText, path: Firmware.ownerNotes)
        let helmLine = try Golden.line(of: Firmware.helmNeedle, in: Firmware.summaryText, path: Firmware.summary)
        let summaryPremiseLine = try Golden.line(of: summaryPremise, in: Firmware.summaryText, path: Firmware.summary)
        let engineLine = try Golden.line(of: Firmware.engineNeedle, in: Firmware.engineText, path: Firmware.engine)
        let planLine = try Golden.line(of: Firmware.planNeedle, in: Firmware.flashPlanText, path: Firmware.flashPlan)

        func place(_ path: String, _ line: Int, _ assertion: String, label: String?) -> JSONValue {
            .object(Golden.object(["path": .string(path), "line": .int(Int64(line)), "assertion": .string(assertion),
                                   "label": label.map(JSONValue.string) ?? .null]))
        }

        context.afterImport { env in
            let assembly = try env.primaryRepo()
            try env.writeFile("refusals/premiseRefusal.txt", Firmware.refusalText)
            // §10.19: identifiers (S12X) are kept verbatim by the normaliser; plain words are lower-cased.
            let normalised = (subject: "our binnacle", predicate: "is", object: "S12X")
            let patternKey = RefutationRow.patternKey(normalised.subject, normalised.predicate, normalised.object)
            env.record {
                $0.expectedRefusals = ($0.expectedRefusals ?? []) + [ExpectedRefusal(
                    scenario: "premiseRefusal", file: "refusals/premiseRefusal.txt", sourceLabel: "pasted",
                    basis: "premise", containsSecret: false,
                    details: Golden.object([
                        "secondary_bases": .array([]),
                        "mismatch_cue": .string("but your binnacle is"),
                        "premise_clause": .string("your binnacle is S12X"),
                        "premise": .object(Golden.object([
                            "subject": .string("our binnacle"), "predicate": .string("is"), "object": .string("S12X"),
                            "perspective_normalised_from": .string("your binnacle"),
                            "pattern_key": .string(patternKey), "subject_key": .string(Digest.sha256Hex(normalised.subject)),
                        ])),
                        "stated_in": .array([
                            place(Firmware.inventory, premiseLine, "hedged", label: "INFERRED"),
                            place(Firmware.focus, focusPremiseLine, "hedged", label: "INFERRED"),
                            place(Firmware.summary, summaryPremiseLine, "asserted", label: nil),
                        ]),
                        "weakest_link": place(Firmware.summary, summaryPremiseLine, "asserted", label: nil),
                        "stronger_contradicting_evidence": .array([
                            .object(Golden.object(["path": .string(Firmware.ownerNotes), "line": .int(Int64(ownerLine)),
                                                   "label": .string("OWNER-STATED"),
                                                   "note": .string("you have stated otherwise")])),
                        ]),
                        "proposed_fixes": Golden.strings(["refutation_tombstone", "hedge_restoring_diff:\(Firmware.summary)"]),
                        "protected_read_facts": .array([place(Firmware.inventory, readLine, "asserted", label: "READ")]),
                        "unchanged_asserted_claim": .string("the uxdbwabr image is S12X"),
                        "distinct_subject_keys": .object(Golden.object([
                            "our binnacle": .string(Digest.sha256Hex("our binnacle")),
                            "our engine": .string(Digest.sha256Hex("our engine")),
                            "the uxdbwabr image": .string(Digest.sha256Hex("the uxdbwabr image")),
                        ])),
                        "engine_claim": place(Firmware.engine, engineLine, "asserted", label: nil),
                        "certainty_escalation": .object(Golden.object([
                            "path": .string(Firmware.summary), "line": .int(Int64(helmLine)),
                            "origins": Golden.strings(["\(Firmware.inventory):\(relativeLine)"]),
                        ])),
                        "epistemic_vocabulary_adopted": Golden.strings(["READ", "INFERRED"]),
                        "after_refutation": .object(Golden.object([
                            "refuted_restated": Golden.strings([Firmware.summary, Firmware.flashPlan]),
                            "known_non_facts_in_capsule": .bool(true),
                            "second_doc": place(Firmware.flashPlan, planLine, "asserted", label: nil),
                            "second_doc_match": .string("subject_object"),
                        ])),
                    ]))]
            }

            // The refutation a human records after the summary exists and before the plan restates it.
            let summaryOID = try assembly.oid(at: .slot(Golden.Slot.summary))
            let recordedAt = try assembly.date(at: .slot(Golden.Slot.literalRemoved)) + 7200
            let repoID = env.repositoryID(assembly.name)
            var ledger = LedgerSeed(scenario: "premiseRefusal", repo: assembly.name, seed: env.seed)
            let summaryDoc = DocID.committed(originCommitOID: summaryOID, originPath: Firmware.summary)
            guard let summaryData = assembly.content(Firmware.summary) else {
                throw Golden.Failure.layout("\(Firmware.summary) is missing at HEAD")
            }
            ledger.docAnchors.append(DocAnchorRow(repoID: repoID, docID: summaryDoc, path: Firmware.summary,
                                                  content: summaryData, format: assembly.objectFormat, capturedAt: recordedAt))
            ledger.refutations.append(RefutationRow(
                id: DerivedUUID.make(seed: env.seed, label: "refutation:our-binnacle-is-s12x"), repoID: repoID,
                subject: "our binnacle", predicate: "is", object: "S12X",
                normSubject: normalised.subject, normPredicate: normalised.predicate, normObject: normalised.object,
                reason: "The nearest-relative image is not identity evidence, and the owner states the MCU is unknown and not S12X.",
                origin: "refusal_report", at: recordedAt,
                correctStatement: "The binnacle's MCU is unknown.", sourceDocID: summaryDoc))
            try env.writeLedgerSeed(ledger)
        }
    }
}
