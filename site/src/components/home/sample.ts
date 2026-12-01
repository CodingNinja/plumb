// The hero's product picture is not drawn by hand: it is what the live example's own check finds when a teammate
// deletes the settings file and speeds up the sensor (src/lib/demo). The document, the Today list and the card
// nearest all come from the same result, so the three plates agree with each other and with the example below.
import { demo } from "../../copy/demo.ts";
import { check, segments, type Finding } from "../../lib/demo/check.ts";
import { initialDoc, projectOf } from "../../lib/demo/project.ts";
import { toneColour, urgencyMark, urgencyTone, type MarkName } from "../../lib/marks.ts";

const F = demo.findings;

/** Fills {name} placeholders in a line of copy. */
export const fill = (text: string, values: Record<string, string | number>) =>
  text.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? `{${k}}`));

export const doc = initialDoc();
const found = check(projectOf(doc, { rename: false, delete: true, speed: true }));

const ORDER: readonly MarkName[] = ["fix-now", "fix-soon", "worth-fixing", "minor", "just-noting"];
const rank = (f: Finding) => ORDER.indexOf(urgencyMark(F[f.kind].urgency));
/** The Today list order: most urgent first, then by line. */
export const findings = [...found].sort((a, b) => rank(a) - rank(b) || a.doc.line - b.doc.line);
if (findings.length !== 2) throw new Error(`Hero sample: expected 2 findings from the example's check, got ${findings.length}.`);

export const urgencyOf = (f: Finding) => F[f.kind].urgency;
export const colourOf = (f: Finding) => toneColour(urgencyTone(urgencyOf(f)));
export const titleOf = (f: Finding) => F[f.kind].title;
export const bodyOf = (f: Finding) => fill(F[f.kind].body, { old: f.said, new: f.actual ?? "" });
export const countText = fill(demo.status.countMany, { count: findings.length });

/** A document line as a reader sees it: text and code parts, each cited part carrying its urgency colour. */
export function docLine(line: number) {
  const raw = doc[line - 1] ?? "";
  return segments(raw).map((s) => {
    const cite = s.code ? findings.find((f) => f.doc.line === line && f.doc.start === s.start) : undefined;
    return { text: s.text, code: s.code, colour: cite ? colourOf(cite) : undefined };
  });
}

/** The cited line in the card's well, without the Markdown backticks. */
export const plainLine = (line: number) => segments(doc[line - 1] ?? "").map((s) => s.text).join("");

/** A finding's evidence as the example shows it: the document line, then the code line or what is missing. */
export const evidenceOf = (f: Finding) => [
  { kind: F.evidenceKinds.doc, text: `${demo.document.path}:${f.doc.line}` },
  f.code ? { kind: F.evidenceKinds.code, text: `${demo.code.path}:${f.code.line}` } : { kind: F.evidenceKinds.missing, text: f.said },
];

/** The card nearest the viewer: the most urgent finding, with its evidence as the example shows it. */
export const lead = findings[0]!;
export const leadEvidence = evidenceOf(lead);
