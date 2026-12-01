// React renditions of the design-system components the example needs, with the same markup and classes as
// src/components/ui (Mark, Tip, Signal, Pill, EvidenceChip, EmptyState). Every word comes in from src/copy.
import { useId, type CSSProperties, type ReactNode } from "react";
import { markTone, splitPath, type MarkName, type Tone } from "../../lib/marks.ts";

export const cx = (...c: (string | false | null | undefined)[]) => c.filter(Boolean).join(" ");

/** A CSS custom property in a style attribute. */
export const sev = (colour: string): CSSProperties => ({ ["--pl-sev" as string]: colour }) as CSSProperties;

/** One mark from the page's sprite. Always hidden: the word beside it carries the meaning. */
export function Mark({ name, size = 16, tone }: { name: MarkName; size?: 10 | 12 | 16; tone?: Tone | false }) {
  const t = tone === false ? null : (tone ?? markTone[name]);
  const svg = (
    <svg className={cx("pl-mark", size !== 16 && `pl-mark--${size}`)} aria-hidden="true" focusable="false">
      <use href={`#m-${name}`} />
    </svg>
  );
  return t ? <span className={`pl-tone-${t}`}>{svg}</span> : svg;
}

/**
 * Tooltip on hover and keyboard focus, in the same words as its accessible description (Tip.astro). With
 * `focusable` false the content is itself a control and points `aria-describedby` at `bubbleId`.
 */
export function Tip(props: { text: string; align?: "start" | "end"; focusable?: boolean; bubbleId?: string; className?: string; children: ReactNode }) {
  const own = useId();
  const { text, align = "start", focusable = true, className, children } = props;
  const id = props.bubbleId ?? own;
  return (
    <span className={cx("pl-tip", align === "end" && "pl-tip--end", className)} tabIndex={focusable ? 0 : undefined} aria-describedby={focusable ? id : undefined} data-pl-tip="">
      {children}
      <span className="pl-tip__bubble" role="tooltip" id={id}>
        {text}
      </span>
    </span>
  );
}

/** A mark with its word beside it; `help` says what it means and what to do. */
export function Signal({ mark, word, help, size = 16, align }: { mark: MarkName; word: string; help: string; size?: 10 | 12 | 16; align?: "start" | "end" }) {
  return (
    <Tip text={help} align={align} className="pl-signal">
      <Mark name={mark} size={size} />
      {word}
    </Tip>
  );
}

/** An outline pill with its tooltip. */
export function Pill({ label, help, align }: { label: string; help: string; align?: "start" | "end" }) {
  return (
    <Tip text={help} align={align} className="pl-pill">
      {label}
    </Tip>
  );
}

/** A picture of an evidence chip (not a link): the kind as a word, then the path, truncated in the middle. */
export function Chip({ kind, text }: { kind: string; text: string }) {
  const [dir, file] = splitPath(text);
  return (
    <span className="pl-chip">
      <span className="pl-chip__kind">{kind}</span>{" "}
      <span className="pl-chip__text">
        {dir && <span className="pl-chip__dir">{dir}</span>}
        <span className="pl-chip__file">{file}</span>
      </span>
    </span>
  );
}

/** What the list says when it has no card to show (EmptyState.astro). */
export function Empty({ mark, tone, title, message, messageClass }: { mark: MarkName; tone?: Tone; title: string; message: string; messageClass?: string }) {
  const art = (
    <svg className="pl-empty__art" viewBox="0 0 16 16" aria-hidden="true" focusable="false" style={tone ? { color: "inherit" } : undefined}>
      <use href={`#m-${mark}`} />
    </svg>
  );
  return (
    <div className="pl-empty td-empty">
      {tone ? <span className={`pl-tone-${tone}`}>{art}</span> : art}
      <h3 className="pl-empty__title">{title}</h3>
      <p className={cx("pl-empty__message", messageClass)}>{message}</p>
    </div>
  );
}
