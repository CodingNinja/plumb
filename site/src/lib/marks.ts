// The design system's mark vocabulary (design-system/components/Marks/README.md). The words here are lookup keys
// for the exact product vocabulary, not display text: components show the words their caller passes from src/copy.

export type MarkName =
  | "up-to-date"
  | "may-be-out-of-date"
  | "needs-a-look"
  | "not-checked-yet"
  | "kept-as-record"
  | "fix-now"
  | "fix-soon"
  | "worth-fixing"
  | "minor"
  | "just-noting"
  | "verified"
  | "suggested"
  | "doc"
  | "plumb";

export type Tone = "ok" | "watch" | "act" | "urgent" | "low" | "neutral" | "verified" | "hypothesis" | "historical";

export type Intent = "reference" | "guide" | "decision" | "exploration" | "plan" | "record" | "agent";

/** Each mark's colour, from the vocabulary table. */
export const markTone: Record<MarkName, Tone | null> = {
  "up-to-date": "ok",
  "may-be-out-of-date": "watch",
  "needs-a-look": "act",
  "not-checked-yet": "neutral",
  "kept-as-record": "historical",
  "fix-now": "urgent",
  "fix-soon": "act",
  "worth-fixing": "watch",
  minor: "low",
  "just-noting": "neutral",
  verified: "verified",
  suggested: "hypothesis",
  doc: null,
  plumb: null,
};

/** Marks with a cut-out, which need --pl-knockout set to the surface they sit on. */
export const knockoutMarks: ReadonlySet<MarkName> = new Set(["fix-now", "fix-soon", "worth-fixing", "verified"]);

const HEALTH: Record<string, MarkName> = {
  "Up to date": "up-to-date",
  "May be out of date": "may-be-out-of-date",
  "Needs a look": "needs-a-look",
  "Not checked yet": "not-checked-yet",
  "Kept as a record": "kept-as-record",
};

const URGENCY: Record<string, MarkName> = {
  "Fix now": "fix-now",
  "Fix soon": "fix-soon",
  "Worth fixing": "worth-fixing",
  Minor: "minor",
  "Just noting": "just-noting",
};

/** The health mark for one of the exact health words. Throws on any other word, so a typo fails the build. */
export function healthMark(word: string): MarkName {
  const m = HEALTH[word];
  if (!m) throw new Error(`"${word}" is not a health word. Use one of: ${Object.keys(HEALTH).join(", ")}.`);
  return m;
}

/** The urgency mark for one of the exact urgency words. Throws on any other word. */
export function urgencyMark(word: string): MarkName {
  const m = URGENCY[word];
  if (!m) throw new Error(`"${word}" is not an urgency word. Use one of: ${Object.keys(URGENCY).join(", ")}.`);
  return m;
}

/** The CSS colour of a tone, for strokes such as the finding card's leading bar. */
export function toneColour(tone: Tone | null): string {
  const v: Record<Tone, string> = {
    ok: "var(--ds-signal-ok)",
    watch: "var(--ds-signal-watch)",
    act: "var(--ds-signal-act)",
    urgent: "var(--ds-signal-urgent)",
    low: "var(--ds-signal-low)",
    neutral: "var(--ds-label-tertiary)",
    verified: "var(--ds-validity-verified)",
    hypothesis: "var(--ds-hypothesis)",
    historical: "var(--ds-temporal-historical)",
  };
  return tone ? v[tone] : "var(--ds-label-tertiary)";
}

/** Geometry of a freshness ring (FreshnessRing README): sizes 16, 28, 56 with line widths 2, 3, 5. */
export function ringGeometry(size: 16 | 28 | 56, score: number | null) {
  const line = size === 56 ? 5 : size === 28 ? 3 : 2;
  const c = size / 2;
  const r = c - line / 2;
  const circumference = 2 * Math.PI * r;
  const clamped = score == null ? null : Math.max(0, Math.min(100, score));
  const arc = clamped == null ? null : (circumference * clamped) / 100;
  return {
    line,
    c,
    r,
    circumference: Number(circumference.toFixed(2)),
    arc: arc == null ? null : Number(arc.toFixed(2)),
  };
}

/**
 * Splits a path so the middle truncates and the file name and line stay visible (EvidenceChip README).
 * "src/can/parser.c:88" -> ["src/can/", "parser.c:88"]; "4c19e02" -> ["", "4c19e02"].
 */
export function splitPath(text: string): [string, string] {
  const i = text.lastIndexOf("/");
  return i < 0 ? ["", text] : [text.slice(0, i + 1), text.slice(i + 1)];
}

export type PillVariant = "outline" | "filled" | "dashed" | "dotted" | "hypothesis" | "text" | "act" | "historical";

/** The pill style the Pill README assigns to each authority word; anything else is a plain outline. */
export function pillVariantFor(word: string): PillVariant {
  const v: Record<string, PillVariant> = {
    "Source of truth": "filled",
    Superseded: "text",
    Archived: "text",
    Proposal: "dashed",
    Inferred: "dotted",
    Contested: "act",
    Historical: "historical",
    Hypothesis: "hypothesis",
    Possible: "hypothesis",
  };
  return v[word] ?? "outline";
}

/** Rows whose document was replaced or archived drop their title to the secondary label (DocumentRow README). */
export function isRetired(badge: string | undefined): boolean {
  return badge === "Superseded" || badge === "Archived" || (badge?.startsWith("Superseded ") ?? false);
}

/** The category tint for a document kind or card category; unknown kinds are references. */
export function intentFor(kind: string): Intent {
  const v: Record<string, Intent> = {
    Reference: "reference",
    Architecture: "reference",
    Guide: "guide",
    "How-to": "guide",
    Decision: "decision",
    Idea: "exploration",
    Exploration: "exploration",
    "Working notes": "exploration",
    Plan: "plan",
    Record: "record",
    Changelog: "record",
    "Agent instructions": "agent",
  };
  return v[kind] ?? "reference";
}

/** The urgency colour of a finding card's leading bar and highlighted evidence. */
export function urgencyTone(word: string): Tone {
  return markTone[urgencyMark(word)] ?? "neutral";
}
