// Package intent is the pure L1 intent classifier (APP_DESIGN §10.7, layer L1): from one document's path, adapter,
// frontmatter, structure features and the generated and Git LFS flags, Classify returns its intent, the confidence
// s1/(s1+s2+1), the intent basis and the per-class scores that explain the choice.
//
// Every weight is a named constant in weights.go. Filename and directory rules are language-agnostic; the
// structure rules that read English headings and the modality rule declare the language "en" and are skipped for a
// document whose language is known and not English. It never reads the store, git or the clock; the adapter in
// indexer/derive (eng_intent.go) builds the inputs and writes the L1 classification columns. The AI step for
// confidence below 0.6 is queued elsewhere and later; this package never produces ai_hypothesis or user.
package intent
