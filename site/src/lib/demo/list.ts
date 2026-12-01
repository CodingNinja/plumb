// The example's Today list between checks. A finding that is still true keeps its place; one that stopped being
// true is replaced in place by a "fixed" line (which the island removes once it has been read); a new finding goes
// in by urgency, then by where it is in the document. Pure, so the order is tested without a browser.
import type { Finding } from "./check.ts";

export type Row = { type: "finding"; key: string; finding: Finding } | { type: "fixed"; key: string; was: Finding };

/** `rank` orders by urgency: lower comes first ("Fix soon" before "Worth fixing"). `stamp` makes fixed keys unique. */
export function reconcile(rows: readonly Row[], found: readonly Finding[], rank: (f: Finding) => number, stamp: number): Row[] {
  const byId = new Map(found.map((f) => [f.id, f]));
  const next: Row[] = rows.map((r) => {
    if (r.type === "fixed") return r;
    const still = byId.get(r.finding.id);
    return still ? { ...r, finding: still } : { type: "fixed", key: `fixed-${r.key}-${stamp}`, was: r.finding };
  });
  const shown = new Set(rows.flatMap((r) => (r.type === "finding" ? [r.finding.id] : [])));
  const order = (a: Finding, b: Finding) => rank(a) - rank(b) || a.doc.line - b.doc.line || a.doc.start - b.doc.start;
  for (const f of [...found].filter((x) => !shown.has(x.id)).sort(order)) {
    const at = next.findIndex((r) => r.type === "finding" && order(r.finding, f) > 0);
    const row: Row = { type: "finding", key: f.id, finding: f };
    if (at < 0) next.push(row);
    else next.splice(at, 0, row);
  }
  return next;
}

/** Findings that appeared since the last list, for the announcement. */
export function added(rows: readonly Row[], found: readonly Finding[]): Finding[] {
  const shown = new Set(rows.flatMap((r) => (r.type === "finding" ? [r.finding.id] : [])));
  return found.filter((f) => !shown.has(f.id));
}

/** Rows that are open findings. */
export const open = (rows: readonly Row[]) => rows.filter((r): r is Extract<Row, { type: "finding" }> => r.type === "finding");
