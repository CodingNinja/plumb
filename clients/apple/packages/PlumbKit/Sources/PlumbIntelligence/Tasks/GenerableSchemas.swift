import FoundationModels
import PlumbClient

// The @Generable output schemas of the six v1 tasks (APP_DESIGN §11.4). Field names and limits follow plumbd's
// validator (backend/internal/intelligence/schema.go, validate.go); `wire` converts each to its plumb.v1 type. Any
// change to a schema here bumps the task's prompt version (Prompts/<task>/v<N>.md) and plumbd's PromptVersion.

// MARK: doc.summarize

@Generable
struct FMDocSummary {
    @Guide(description: "One sentence, at most 25 words. Keep any uncertainty words from the source.")
    var oneLiner: String
    @Guide(description: "At most 3 sentences")
    var abstract: String
    @Guide(description: "Numbers of the sentences the summary rests on", .maximumCount(5))
    var keySentences: [Int]
}

/// The reduce step of a long document's summary: it sees the parts' one-line digests only, never their text.
@Generable
struct FMSummaryReduce {
    @Guide(description: "One sentence, at most 25 words. Keep any uncertainty words from the parts.")
    var oneLiner: String
    @Guide(description: "At most 3 sentences")
    var abstract: String
}

// MARK: change.explain

@Generable
enum FMChangeKind {
    case added, removed, changedMeaning, clarified, reorganized, cosmetic

    var wire: String {
        switch self {
        case .added: "added"
        case .removed: "removed"
        case .changedMeaning: "changed_meaning"
        case .clarified: "clarified"
        case .reorganized: "reorganized"
        case .cosmetic: "cosmetic"
        }
    }
}

@Generable
struct FMConceptChange {
    var kind: FMChangeKind
    @Guide(description: "Concept affected, 2-6 words")
    var concept: String
    @Guide(description: "What it said before, at most 20 words, empty if added")
    var before: String
    @Guide(description: "What it says now, at most 20 words, empty if removed")
    var after: String
    @Guide(description: "Numbers of the old sentences", .maximumCount(4))
    var oldSentences: [Int]
    @Guide(description: "Numbers of the new sentences", .maximumCount(4))
    var newSentences: [Int]
}

@Generable
struct FMChangeExplanation {
    @Guide(.maximumCount(6))
    var changes: [FMConceptChange]
}

// MARK: answer.cite and fix.prompt.draft

@Generable
struct FMCitedSentence {
    var text: String
    @Guide(description: "Numbers of the evidence it rests on", .maximumCount(3))
    var sources: [Int]
}

@Generable
struct FMCitedAnswer {
    @Guide(.maximumCount(8))
    var sentences: [FMCitedSentence]
    @Guide(description: "True if the evidence does not establish an answer")
    var insufficient: Bool
}

@Generable
struct FMFixPromptDraft {
    @Guide(description: "A short title, at most 8 words")
    var title: String
    @Guide(.maximumCount(8))
    var sentences: [FMCitedSentence]
    @Guide(description: "One sentence: how to tell the fix worked")
    var acceptanceCheck: FMCitedSentence
}

// MARK: duplicate.adjudicate

@Generable
enum FMDuplicateVerdict {
    case sameContentKeepOne, sameTopicDifferentConclusions, complementary, notDuplicates

    var wire: String {
        switch self {
        case .sameContentKeepOne: "same_content_keep_one"
        case .sameTopicDifferentConclusions: "same_topic_different_conclusions"
        case .complementary: "complementary"
        case .notDuplicates: "not_duplicates"
        }
    }
}

@Generable
struct FMDuplicateAdjudication {
    var verdict: FMDuplicateVerdict
    @Guide(description: "Number of the candidate that appears most current and complete, or -1")
    var likelyPrimary: Int
    @Guide(description: "Where they differ, short", .maximumCount(3))
    var divergences: [String]
    @Guide(description: "Numbers of the evidence that decides it", .maximumCount(4))
    var citedEvidence: [Int]
    @Guide(description: "Why, at most 2 sentences")
    var reasoning: String
}

// MARK: contradiction.check

@Generable
enum FMContradictionVerdict {
    case contradict, compatible, differentScopeOrTime, unclear

    var wire: String {
        switch self {
        case .contradict: "contradict"
        case .compatible: "compatible"
        case .differentScopeOrTime: "different_scope_or_time"
        case .unclear: "unclear"
        }
    }
}

@Generable
struct FMContradictionCheck {
    var verdict: FMContradictionVerdict
    @Guide(description: "If differentScopeOrTime: what distinguishes them; otherwise empty")
    var distinguishingFactor: String
    @Guide(description: "Exact short quote from a or b that decides it")
    var decisiveQuote: String
    @Guide(description: "Numbers of the evidence that decides it", .maximumCount(2))
    var citedEvidence: [Int]
    @Guide(description: "Why, at most 2 sentences")
    var reasoning: String
}

// MARK: Wire conversion

private func ints(_ xs: [Int]) -> [Int64] { xs.map(Int64.init) }
private func optional(_ s: String) -> String? {
    let t = s.trimmingCharacters(in: .whitespacesAndNewlines)
    return t.isEmpty ? nil : t
}

extension FMDocSummary {
    var wire: AIDocSummary { AIDocSummary(oneLiner: oneLiner, abstract: optional(abstract), keySentences: ints(keySentences)) }
}

extension FMConceptChange {
    var wire: AIConceptChange {
        AIConceptChange(
            kind: kind.wire, concept: concept, before: optional(before), after: optional(after),
            oldSentences: oldSentences.isEmpty ? nil : ints(oldSentences),
            newSentences: newSentences.isEmpty ? nil : ints(newSentences)
        )
    }
}

extension FMCitedSentence {
    var wire: AICitedSentence { AICitedSentence(text: text, sources: ints(sources)) }
}

extension FMCitedAnswer {
    var wire: AICitedAnswer { AICitedAnswer(sentences: sentences.map(\.wire), insufficient: insufficient) }
}

extension FMFixPromptDraft {
    var wire: AIFixPromptDraft {
        AIFixPromptDraft(title: optional(title), sentences: sentences.map(\.wire), acceptanceCheck: acceptanceCheck.wire)
    }
}

extension FMDuplicateAdjudication {
    var wire: AIDuplicateAdjudication {
        AIDuplicateAdjudication(
            verdict: verdict.wire, likelyPrimary: Int64(likelyPrimary),
            divergences: divergences.compactMap(optional).nilIfEmpty, citedEvidence: ints(citedEvidence),
            reasoning: optional(reasoning)
        )
    }
}

extension FMContradictionCheck {
    var wire: AIContradictionCheck {
        AIContradictionCheck(
            verdict: verdict.wire, distinguishingFactor: optional(distinguishingFactor), decisiveQuote: decisiveQuote,
            citedEvidence: ints(citedEvidence), reasoning: optional(reasoning)
        )
    }
}

extension Array {
    fileprivate var nilIfEmpty: Self? { isEmpty ? nil : self }
}
