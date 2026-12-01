// Package annrules serves annotations.list and annotations.revoke: the scope rules ("intentional for docs like
// this") and refutations a person has recorded, and the way to take each one back (Settings > Annotations).
//
// A revoke is a judgment like the others: it is recorded for Undo and the change feed, and it pokes the
// repository's L2 refresh so the next derivation no longer applies the rule (its findings come back) or the
// refutation (agents may be told the statement again).
package annrules
