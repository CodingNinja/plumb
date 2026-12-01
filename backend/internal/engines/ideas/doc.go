// Package ideas is the pure ideas engine (APP_DESIGN §10.10, §15.4 investigationWithIdeas): from the text and sections
// of one document it finds the ideas the repository wrote down and parked (items under Alternatives, Options
// considered, Rejected, Not chosen, Future work, Open questions, Deferred, Parking lot, Out of scope, Later and Ideas
// headings, the non-chosen options of a decision, the unchecked tasks of a completed plan), gives each a status from
// the heading or from explicit words, pulls out the revisit condition, applies the abandoned rule and passes through
// the TODO/FIXME ideas the code-comment adapter extracted. No clock, git, store or file read: the tip's commit time
// and the document's facts are inputs. Decisions: decisions/m5-18-idea-rules.md.
package ideas
