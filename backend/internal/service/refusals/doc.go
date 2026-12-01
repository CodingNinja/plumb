// Package refusals serves refusals.analyse, the "Why did it say no?" report (APP_DESIGN 4.5.11): the most likely
// source of an agent's refusal, whether it is still true, and one-step fixes.
//
// Everything is deterministic and bounded; no AI is used and the pasted text is never stored. A refusal that cites
// rules is matched by wording and subject against the agent instruction rules (query.MatchDirectives); one that says
// the request does not fit the project is looked up as a premise in the claims of the default snapshot
// (query.AnalyseStores). A refusal that reads as a safety boundary or a harness error gets no project source: it does
// not come from the project's instructions, and the report says so.
package refusals
