import Foundation

extension DocsScenarios {
    /// An exact copy, a near duplicate (J about 0.7, containment at least 0.7) and one section that appears in two guides.
    static func exactAndNearDupes(_ context: ScenarioContext) throws {
        let repo = try context.primaryRepo()
        let repoName = repo.name

        // Exact copy: docs/setup-copy.md is byte-identical to docs/setup.md.
        let bench = """
        # Bench setup

        Mount the controller on the bench plate and connect the CAN adapter to the first port. Power the supply
        before the adapter, check that the status light turns green and leave the rig for one minute to warm up.
        """ + "\n"
        repo.write("docs/setup.md", bench, at: .fraction(1, of: 10))
        repo.write("docs/setup-copy.md", bench, at: .fraction(3, of: 10))
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "exactAndNearDupes", repo: repoName, kind: "exact",
                members: ["docs/setup-copy.md", "docs/setup.md"], canonical: "docs/setup.md",
                details: ["method": .string("normalized_sha256")]
            ))
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "exactAndNearDupes", repo: repoName, kind: "version_family",
                members: ["docs/setup-copy.md", "docs/setup.md"], canonical: "docs/setup.md",
                details: ["stem": .string("setup")]
            ))
        }
        try context.expect(rule: DocsCommon.Rule.exactDuplicate, path: "docs/setup-copy.md", line: .document,
                           severity: .medium, basis: .observed,
                           details: ["duplicate_of": .string("docs/setup.md")])

        // Near duplicate: TRIM_PLAN_V2.md reuses most of TRIM_ARCHITECTURE.md.
        var rng = context.rng("trim")
        let base = Prose.words(&rng, count: 300)
        let original = Prose.render(title: "Trim the gateway footprint", words: base)
            + "\nSee also [the plan](TRIM_PLAN_V2.md).\n"
        let (revised, overlap) = try nearCopy(of: base, original: original, titleOfCopy: "Trim plan for the gateway footprint")
        repo.write("TRIM_ARCHITECTURE.md", original, at: .fraction(1, of: 2))
        repo.write("TRIM_PLAN_V2.md", revised, at: .fraction(2, of: 3))
        let jaccard = (overlap.jaccard * 100).rounded() / 100
        let containment = (overlap.containment * 100).rounded() / 100
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "exactAndNearDupes", repo: repoName, kind: "near_duplicate",
                members: ["TRIM_ARCHITECTURE.md", "TRIM_PLAN_V2.md"], canonical: nil,
                details: ["jaccard": .double(jaccard), "containment": .double(containment),
                          "shingle_words": .int(Int64(Shingles.size))]
            ))
        }
        try context.expect(rule: DocsCommon.Rule.nearDuplicate, path: "TRIM_PLAN_V2.md", line: .document,
                           severity: .medium, basis: .inferred,
                           details: ["of": .string("TRIM_ARCHITECTURE.md"), "jaccard": .double(jaccard),
                                     "containment": .double(containment)])

        // Section duplicate: one section appears word for word in two guides.
        let section = """

        ## Calibrating the sensor offsets

        Before the first run of the day, hold the rig at rest and record ten seconds of every channel. Average each
        channel, write the result into the offset table and restart the decoder so that the new offsets apply. If a
        channel moves by more than the tolerance between two calibrations, check the connector before you trust the
        reading, and note the change in the rig log.

        """
        for name in ["operator-guide", "dashboard"] {
            DocsCommon.append(repo, DocsCommon.guidePath(name), section, at: .fraction(2, of: 5))
        }
        context.record { expectations in
            expectations.expectedClusters.append(ExpectedCluster(
                scenario: "exactAndNearDupes", repo: repoName, kind: "section_duplicate",
                members: ["docs/dashboard.md", "docs/operator-guide.md"], canonical: nil,
                details: ["heading": .string("Calibrating the sensor offsets"), "simhash_hamming": .int(0)]
            ))
        }
    }

    /// Replaces words of the base text until the 5-word shingle Jaccard against the original is closest to 0.70.
    static func nearCopy(of base: [String], original: String, titleOfCopy: String) throws
        -> (text: String, overlap: (jaccard: Double, containment: Double)) {
        let originalShingles = Shingles.set(original)
        var best: (text: String, jaccard: Double, containment: Double)?
        for count in 1 ... 30 {
            var words = base
            for k in 0 ..< count {
                words[14 + 9 * k] = Prose.fresh[k % Prose.fresh.count]
            }
            let text = Prose.render(title: titleOfCopy, words: words)
            let shingles = Shingles.set(text)
            let jaccard = Shingles.jaccard(originalShingles, shingles)
            let containment = Shingles.containment(of: shingles, in: originalShingles)
            if best == nil || abs(jaccard - 0.70) < abs(best!.jaccard - 0.70) { best = (text, jaccard, containment) }
        }
        guard let best, abs(best.jaccard - 0.70) <= 0.03, best.containment >= 0.70 else {
            throw DocsPlantError.nearDuplicateOutOfRange
        }
        return (best.text, (best.jaccard, best.containment))
    }
}

enum DocsPlantError: Error, CustomStringConvertible {
    case nearDuplicateOutOfRange

    var description: String {
        switch self {
        case .nearDuplicateOutOfRange: "could not plant a near duplicate with J about 0.70 and containment >= 0.70"
        }
    }
}
