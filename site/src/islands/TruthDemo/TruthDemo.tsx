// The live example (BRIEF 8.3): the visitor changes the code and sees the document's state change. A real check
// (src/lib/demo) runs on every change; the words are the lead's (src/copy/demo.ts). Server-rendered in the
// "Up to date" state, so it is complete before any script loads; with script off the change buttons are hidden by
// CSS (`scripting: none`) and the no-script sentence shows instead. Place it with <TruthDemo client:visible />.
import { useEffect, useId, useLayoutEffect, useReducer, useRef, type ReactNode } from "react";
import { demo } from "../../copy/demo.ts";
import { toneColour, urgencyMark, urgencyTone } from "../../lib/marks.ts";
import { check, fixDoc, segments, type Finding } from "../../lib/demo/check.ts";
import { added, open, reconcile, type Row } from "../../lib/demo/list.ts";
import { CHANGE_IDS, NO_CHANGES, initialDoc, projectOf, type ChangeId, type Changes } from "../../lib/demo/project.ts";
import { Chip, Empty, Mark, Pill, Signal, Tip, sev } from "./parts.tsx";
import "./TruthDemo.css";

const F = demo.findings;
const fill = (s: string, v: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (m, k: string) => String(v[k] ?? m));

const URGENCY_ORDER = ["fix-now", "fix-soon", "worth-fixing", "minor", "just-noting"];
const urgencyOf = (f: Finding) => F[f.kind].urgency;
const rank = (f: Finding) => URGENCY_ORDER.indexOf(urgencyMark(urgencyOf(f)));
const colourOf = (f: Finding) => toneColour(urgencyTone(urgencyOf(f)));

function bodyOf(f: Finding): string {
  if (f.kind !== "file" && f.actual === undefined) throw new Error(`The example's code has nothing to offer for ${f.id}.`);
  return fill(F[f.kind].body, { old: f.said, new: f.actual ?? "" });
}

type Trigger = { kind: "change"; id: ChangeId; on: boolean } | { kind: "fix"; id: string } | null;

interface State {
  changes: Changes;
  doc: readonly string[];
  /** The document as it was when the cards were found; their offsets point into it. */
  seen: readonly string[];
  rows: Row[];
  checking: boolean;
  /** Bumped by every change and fix, so a newer press restarts the "Checking…" moment. */
  rev: number;
  trigger: Trigger;
  /** The last change in words, shown under the buttons. */
  note: string;
  /** What the live region says; `said` alternates so the same sentence twice is still read. */
  announce: string;
  said: number;
  /** The finding whose "Fix it" button had focus, so focus moves to the line that replaces its card. */
  focusFixed: string | null;
}

type Action = { type: "toggle"; id: ChangeId } | { type: "fix"; finding: Finding; focused: boolean } | { type: "checked" } | { type: "gone"; key: string } | { type: "reset" };

const start = (): State => ({ changes: NO_CHANGES, doc: initialDoc(), seen: initialDoc(), rows: [], checking: false, rev: 0, trigger: null, note: "", announce: "", said: 0, focusFixed: null });

function say(s: State, text: string): State {
  return { ...s, announce: text, said: s.said + 1 };
}

function reducer(s: State, a: Action): State {
  switch (a.type) {
    case "toggle": {
      const on = !s.changes[a.id];
      const change = demo.changes.find((c) => c.id === a.id);
      return { ...s, changes: { ...s.changes, [a.id]: on }, checking: true, rev: s.rev + 1, trigger: { kind: "change", id: a.id, on }, note: on && change ? change.done : "", focusFixed: null };
    }
    case "fix":
      return { ...s, doc: fixDoc(s.doc, a.finding), checking: true, rev: s.rev + 1, trigger: { kind: "fix", id: a.finding.id }, focusFixed: a.focused ? a.finding.id : null };
    case "checked": {
      if (!s.checking) return s;
      const found = check(projectOf(s.doc, s.changes));
      const fresh = added(s.rows, found);
      const before = open(s.rows).length;
      const rows = reconcile(s.rows, found, rank, s.rev);
      const next = { ...s, rows, seen: s.doc, checking: false };
      const change = s.trigger?.kind === "change" && s.trigger.on ? (demo.changes.find((c) => c.id === (s.trigger as { id: ChangeId }).id)?.done ?? "") : "";
      const first = [...fresh].sort((x, y) => rank(x) - rank(y) || x.doc.line - y.doc.line)[0];
      let words: string;
      if (first) words = fill(demo.announce.found, { count: fresh.length, title: F[first.kind].title });
      else if (found.length === 0 && before > 0) words = demo.announce.cleared;
      else if (found.length < before) words = F.fixed;
      else if (found.length === 0) words = demo.status.upToDate.help;
      else words = found.length === 1 ? demo.status.countOne : fill(demo.status.countMany, { count: found.length });
      return say(next, [change, words].filter(Boolean).join(" "));
    }
    case "gone":
      return { ...s, rows: s.rows.filter((r) => r.key !== a.key), focusFixed: null };
    case "reset": {
      const changed = s.rows.length > 0 || CHANGE_IDS.some((id) => s.changes[id]) || s.doc.some((l, i) => l !== initialDoc()[i]);
      const fresh = { ...start(), rev: s.rev + 1, said: s.said };
      return changed ? say(fresh, demo.status.upToDate.help) : fresh;
    }
  }
}

/** The standard reveal duration from the tokens, in ms; 0 under Reduce Motion, which skips the "Checking…" moment. */
function checkingDelay(el: Element | null): number {
  if (typeof window === "undefined" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return 0;
  const v = el ? getComputedStyle(el).getPropertyValue("--ds-duration-standard").trim() : "";
  const n = parseFloat(v);
  if (!Number.isFinite(n)) return 300;
  return v.endsWith("ms") ? n : n * 1000;
}

/** One line of text with some [start, end) ranges marked in the urgency colour. */
function marked(text: string, offset: number, marks: { start: number; end: number; colour: string }[]): ReactNode[] {
  const out: ReactNode[] = [];
  let at = 0;
  for (const m of marks.map((x) => ({ ...x, start: x.start - offset, end: x.end - offset })).filter((x) => x.end > 0 && x.start < text.length).sort((x, y) => x.start - y.start)) {
    const s = Math.max(at, m.start);
    if (s > at) out.push(text.slice(at, s));
    out.push(
      <mark key={s} className="td-cite" style={sev(m.colour)}>
        {text.slice(s, m.end)}
      </mark>,
    );
    at = m.end;
  }
  if (at < text.length) out.push(text.slice(at));
  return out;
}

/** The document line as a reader sees it: backticked parts in code style, cited parts underlined. */
function DocLine({ raw, line, findings }: { raw: string; line: number; findings: Finding[] }) {
  const cites = findings.filter((f) => f.doc.line === line).map((f) => ({ start: f.doc.start, end: f.doc.end, colour: colourOf(f) }));
  return (
    <p className="td-doc__line">
      {segments(raw).map((s) => {
        const inner = marked(s.text, s.start, cites);
        return s.code ? <code key={s.start}>{inner}</code> : <span key={s.start}>{inner}</span>;
      })}
    </p>
  );
}

/** The cited document line in the card's sunken well, without the Markdown backticks. */
function Quote({ raw, f }: { raw: string; f: Finding }) {
  const plain = segments(raw).map((p) => p.text).join("");
  // Offsets in the plain line: the raw offset less the backticks before it.
  const start = f.doc.start - (raw.slice(0, f.doc.start).match(/`/g) ?? []).length;
  return (
    <pre className="pl-well pl-well--quote" style={sev(colourOf(f))}>
      <span className="ln" aria-hidden="true">
        {f.doc.line}
      </span>
      {marked(plain, 0, [{ start, end: start + (f.doc.end - f.doc.start), colour: colourOf(f) }])}
    </pre>
  );
}

function Card({ f, raw, onFix }: { f: Finding; raw: string; onFix: (f: Finding, focused: boolean) => void }) {
  const tip = useId();
  const urgency = urgencyOf(f);
  const evidence: [string, string][] = [[F.evidenceKinds.doc, `${demo.document.path}:${f.doc.line}`], f.code ? [F.evidenceKinds.code, `${demo.code.path}:${f.code.line}`] : [F.evidenceKinds.missing, f.said]];
  return (
    <article className="pl-card pl-finding td-card" style={sev(colourOf(f))}>
      <div className="pl-finding__head">
        <Signal mark={urgencyMark(urgency)} word={urgency} help={F.urgencyHelp[urgency]} size={12} />
        <span className="pl-spacer" />
        <Pill label={F.state} help={F.stateHelp} align="end" />
      </div>
      <h4 className="pl-finding__title">{F[f.kind].title}</h4>
      <p className="pl-finding__body">{bodyOf(f)}</p>
      <p className="pl-finding__done">{F.done}</p>
      <div className="pl-finding__evidence" role="group" aria-label={F.evidenceLabel}>
        {evidence.map(([kind, text]) => (
          <Chip key={kind} kind={kind} text={text} />
        ))}
      </div>
      <Quote raw={raw} f={f} />
      <div className="pl-finding__actions">
        <Tip text={F.fixHelp} focusable={false} bubbleId={tip}>
          <button type="button" className="pl-button pl-button--plain td-fix" aria-describedby={tip} onClick={(e) => onFix(f, e.currentTarget === document.activeElement)}>
            {F.fix}
          </button>
        </Tip>
      </div>
    </article>
  );
}

function FixedLine({ row, focus, onGone, listRef }: { row: Extract<Row, { type: "fixed" }>; focus: boolean; onGone: (key: string) => void; listRef: React.RefObject<HTMLElement | null> }) {
  const ref = useRef<HTMLParagraphElement>(null);
  // Before paint, so focus never rests on the page body between the card leaving and this line arriving.
  useLayoutEffect(() => {
    if (focus) ref.current?.focus();
  }, [focus]);
  return (
    <p
      ref={ref}
      tabIndex={-1}
      className="td-fixed"
      onAnimationEnd={(e) => {
        if (e.animationName !== "td-leave") return;
        if (ref.current?.contains(document.activeElement)) listRef.current?.focus();
        onGone(row.key);
      }}
    >
      <Mark name="up-to-date" size={12} />
      <span>{F.fixed}</span>
    </p>
  );
}

export default function TruthDemo() {
  const [s, dispatch] = useReducer(reducer, undefined, start);
  const ids = { title: useId(), win: useId(), changes: useId(), today: useId() };
  const root = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);

  // The "Checking…" moment: the newest press wins.
  useEffect(() => {
    if (!s.checking) return;
    const delay = checkingDelay(root.current);
    if (delay === 0) return; // press() has already checked
    const t = window.setTimeout(() => dispatch({ type: "checked" }), delay);
    return () => window.clearTimeout(t);
  }, [s.checking, s.rev]);

  // Esc hides the tooltip under the pointer or focus until the pointer leaves or focus moves (WCAG 1.4.13).
  useEffect(() => {
    const el = root.current;
    if (!el) return;
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      el.querySelectorAll("[data-pl-tip]").forEach((t) => t.matches(":hover, :focus-within") && t.setAttribute("data-dismissed", ""));
    };
    const reset = (e: Event) => {
      const t = (e.target as Element | null)?.closest?.("[data-pl-tip]");
      const to = (e as FocusEvent).relatedTarget as Node | null;
      if (t && !(to && t.contains(to))) t.removeAttribute("data-dismissed");
    };
    document.addEventListener("keydown", key);
    el.addEventListener("pointerout", reset);
    el.addEventListener("focusout", reset);
    return () => {
      document.removeEventListener("keydown", key);
      el.removeEventListener("pointerout", reset);
      el.removeEventListener("focusout", reset);
    };
  }, []);

  const press = (a: Action) => {
    dispatch(a);
    if (checkingDelay(root.current) === 0) dispatch({ type: "checked" });
  };

  const project = projectOf(s.doc, s.changes);
  const findings = open(s.rows).map((r) => r.finding);
  // While a check runs the text has moved under the old findings, so nothing is underlined until it finishes.
  const cited = s.checking ? [] : findings;
  const status = s.checking
    ? { mark: "not-checked-yet" as const, ...demo.status.checking }
    : findings.length > 0
      ? { mark: "needs-a-look" as const, ...demo.status.needsALook }
      : { mark: "up-to-date" as const, ...demo.status.upToDate };
  const count = findings.length === 1 ? demo.status.countOne : fill(demo.status.countMany, { count: findings.length });
  const codeMarks = (line: number) => cited.flatMap((f) => (f.code && f.code.line === line ? [{ start: f.code.start, end: f.code.end, colour: colourOf(f) }] : []));

  return (
    <div className="td" ref={root}>
      <h2 id={ids.title} className="t-web-h1 td__title">
        {demo.title}
      </h2>
      <p className="t-web-body td__intro">{demo.intro}</p>

      <div className="pl-window pl-root td-window" role="group" aria-labelledby={ids.win}>
        <div className="pl-window__bar">
          <span className="pl-window__lights" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span className="pl-window__title" id={ids.win}>
            {demo.windowTitle}
          </span>
        </div>
        <div className="pl-window__body td-body">
          <div className="td-grid">
            <div className="td-work">
              <div className="td-part">
                <h3 className="td-label">{demo.document.label}</h3>
                <div className="pl-paper td-doc">
                  <div className="td-doc__head">
                    <span className="td-path">{demo.document.path}</span>
                    <span className="pl-spacer" />
                    <Signal mark={status.mark} word={status.word} help={status.help} align="end" />
                  </div>
                  <p className="td-doc__title">{demo.document.title}</p>
                  {s.doc.map((raw, i) => (
                    <DocLine key={i} raw={raw} line={i + 1} findings={cited} />
                  ))}
                </div>
              </div>

              <div className="td-part">
                <h3 className="td-label">
                  {demo.code.label} <span className="td-path">{demo.code.path}</span>
                </h3>
                <pre className="pl-well td-code">
                  {project.code.map((l, i) => (
                    <span className="td-code__line" key={i}>
                      <span className="ln" aria-hidden="true">
                        {i + 1}
                      </span>
                      {marked(l, 0, codeMarks(i + 1))}
                      {"\n"}
                    </span>
                  ))}
                </pre>
                <h4 className="td-sublabel">{demo.code.filesLabel}</h4>
                <ul className="td-files">
                  {project.files.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              </div>

              <div className="td-changes" role="group" aria-labelledby={ids.changes}>
                <p className="td-label" id={ids.changes}>
                  {demo.changesLabel}
                </p>
                <div className="td-buttons">
                  {demo.changes.map((c) => (
                    <button key={c.id} type="button" className="pl-button pl-button--secondary td-change" onClick={() => press({ type: "toggle", id: c.id })}>
                      {s.changes[c.id] ? c.undo : c.label}
                    </button>
                  ))}
                  <button type="button" className="pl-button pl-button--plain td-reset" onClick={() => press({ type: "reset" })}>
                    {demo.reset}
                  </button>
                </div>
                <p className="td-note">{s.note}</p>
              </div>
              <p className="td-noscript">{demo.noScript}</p>
            </div>

            <div className="td-today" ref={list} tabIndex={-1} aria-busy={s.checking}>
              {s.rows.length > 0 ? (
                <>
                  <h3 className="td-today__head" id={ids.today}>
                    {s.checking ? <Signal mark="not-checked-yet" word={demo.status.checking.word} help={demo.status.checking.help} /> : findings.length > 0 ? count : <Signal mark="up-to-date" word={demo.status.upToDate.word} help={demo.status.upToDate.help} />}
                  </h3>
                  <ol className="td-list" aria-labelledby={ids.today}>
                    {s.rows.map((r) => (
                      <li key={r.key}>
                        {r.type === "finding" ? (
                          <Card f={r.finding} raw={s.seen[r.finding.doc.line - 1] ?? ""} onFix={(f, focused) => press({ type: "fix", finding: f, focused })} />
                        ) : (
                          <FixedLine row={r} focus={s.focusFixed === r.was.id && r.key.endsWith(`-${s.rev}`)} listRef={list} onGone={(key) => dispatch({ type: "gone", key })} />
                        )}
                      </li>
                    ))}
                  </ol>
                </>
              ) : s.checking ? (
                <Empty mark="not-checked-yet" title={demo.status.checking.word} message={demo.status.checking.help} />
              ) : (
                <Empty mark="up-to-date" title={demo.empty.title} message={demo.empty.body} messageClass="td-empty__next" />
              )}
            </div>
          </div>
        </div>
      </div>
      <p className="visually-hidden" role="status" aria-live="polite">
        {s.announce ? s.announce + (s.said % 2 ? " " : "") : ""}
      </p>
    </div>
  );
}
