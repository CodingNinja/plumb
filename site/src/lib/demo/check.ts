// The live example's check (BRIEF 8.3): the idea behind Plumb at toy size. It reads the backticked parts of the
// document and looks for each one in the code:
//   - a name followed by `()` must be a function the code defines;
//   - a path must be in the project's file list;
//   - `NAME` = `N` must match the value the code gives that constant.
// Pure: the same project always gives the same findings, in document order. Each finding carries its evidence (the
// document line, and the code line or nothing when the thing is missing) and the text that would make the document
// match the code.
import type { Project } from "./project.ts";

export type FindingKind = "symbol" | "file" | "value";

/** A place in a line: 1-based line number and the [start, end) offsets of the text. */
export interface Place {
  line: number;
  start: number;
  end: number;
}

export interface Finding {
  /** Stable while the same sentence has the same kind of problem: "symbol:2". */
  id: string;
  kind: FindingKind;
  /** The backticked text in the document (inside the backticks). */
  doc: Place;
  /** What the document says: "parse_packet_v1", "config/trim.toml", "10". */
  said: string;
  /** What the code has instead (the closest function, the constant's value); absent when it is simply missing. */
  actual?: string;
  /** Where the code shows it; absent when the evidence is that it is missing. */
  code?: Place;
  /** The text that replaces the backticked part so the document matches the code. */
  fix: string;
}

/** A line of the document split into plain text and backticked code, with offsets into the raw line. */
export interface Segment {
  text: string;
  code: boolean;
  /** Offsets of `text` in the raw line (for code, inside the backticks). */
  start: number;
  end: number;
}

export function segments(line: string): Segment[] {
  const out: Segment[] = [];
  let at = 0;
  for (const m of line.matchAll(/`([^`]+)`/g)) {
    const i = m.index ?? 0;
    if (i > at) out.push({ text: line.slice(at, i), code: false, start: at, end: i });
    const inner = m[1] ?? "";
    out.push({ text: inner, code: true, start: i + 1, end: i + 1 + inner.length });
    at = i + m[0].length;
  }
  if (at < line.length) out.push({ text: line.slice(at), code: false, start: at, end: line.length });
  return out;
}

const KEYWORDS = new Set(["if", "for", "while", "switch", "return", "sizeof", "else", "do"]);

/** Functions the code defines, with where each name sits: `int name(...) {`. */
export function definedFunctions(code: readonly string[]): { name: string; at: Place }[] {
  const out: { name: string; at: Place }[] = [];
  code.forEach((l, i) => {
    const m = /^\s*[A-Za-z_][\w\s*]*?[\s*]([A-Za-z_]\w*)\s*\([^;]*\)\s*\{\s*$/.exec(l);
    const name = m?.[1];
    if (!name || KEYWORDS.has(name)) return;
    const start = l.indexOf(`${name}(`) >= 0 ? l.indexOf(`${name}(`) : l.indexOf(name);
    out.push({ name, at: { line: i + 1, start, end: start + name.length } });
  });
  return out;
}

/** Constants the code defines (`#define NAME value` or `const … NAME = value;`), with where each value sits. */
export function definedConstants(code: readonly string[]): Map<string, { value: string; at: Place }> {
  const out = new Map<string, { value: string; at: Place }>();
  code.forEach((l, i) => {
    const m = /^\s*#define\s+([A-Z_][A-Z0-9_]*)\s+(\S+)/.exec(l) ?? /^\s*(?:static\s+)?const\s+\w+\s+([A-Z_][A-Z0-9_]*)\s*=\s*([^;\s]+)\s*;/.exec(l);
    const name = m?.[1];
    const value = m?.[2];
    if (!name || value === undefined || out.has(name)) return;
    const start = l.lastIndexOf(value);
    out.set(name, { value, at: { line: i + 1, start, end: start + value.length } });
  });
  return out;
}

/** Edit distance, for "the closest is …". */
export function distance(a: string, b: string): number {
  const row = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    let diag = row[0] ?? 0;
    row[0] = i;
    for (let j = 1; j <= b.length; j++) {
      const up = row[j] ?? 0;
      row[j] = Math.min(up + 1, (row[j - 1] ?? 0) + 1, diag + (a[i - 1] === b[j - 1] ? 0 : 1));
      diag = up;
    }
  }
  return row[b.length] ?? 0;
}

const isPath = (s: string) => /^[\w.-]+(?:\/[\w.-]+)+$/.test(s) || /^[\w-]+\.[A-Za-z0-9]+$/.test(s);

/** Where settings live once a mentioned settings file is gone: the code file that defines the constants. */
function settingsHome(project: Project): string {
  return definedConstants(project.code).size > 0 ? project.codePath : (project.files[0] ?? project.codePath);
}

export function check(project: Project): Finding[] {
  const fns = definedFunctions(project.code);
  const consts = definedConstants(project.code);
  const files = new Set(project.files);
  const out: Finding[] = [];

  project.doc.forEach((raw, i) => {
    const line = i + 1;
    const segs = segments(raw);
    const used = new Set<number>();

    // `NAME` = `N`: a code segment, " = ", then another code segment.
    segs.forEach((s, k) => {
      const eq = segs[k + 1];
      const v = segs[k + 2];
      if (!s.code || !eq || !v || eq.code || !v.code || eq.text.trim() !== "=" || !/^[A-Z_][A-Z0-9_]*$/.test(s.text)) return;
      used.add(k).add(k + 2);
      const c = consts.get(s.text);
      if (!c || c.value === v.text) return;
      out.push({ id: `value:${line}`, kind: "value", doc: { line, start: v.start, end: v.end }, said: v.text, actual: c.value, code: c.at, fix: c.value });
    });

    segs.forEach((s, k) => {
      if (!s.code || used.has(k)) return;
      const doc = { line, start: s.start, end: s.end };
      const call = /^([A-Za-z_]\w*)\(\)$/.exec(s.text);
      if (call?.[1]) {
        const name = call[1];
        if (fns.some((f) => f.name === name)) return;
        const closest = [...fns].sort((a, b) => distance(name, a.name) - distance(name, b.name))[0];
        out.push(
          closest
            ? { id: `symbol:${line}`, kind: "symbol", doc, said: name, actual: closest.name, code: closest.at, fix: `${closest.name}()` }
            : { id: `symbol:${line}`, kind: "symbol", doc, said: name, fix: s.text },
        );
        return;
      }
      if (isPath(s.text) && !files.has(s.text)) {
        out.push({ id: `file:${line}`, kind: "file", doc, said: s.text, fix: settingsHome(project) });
      }
    });
  });

  return out.sort((a, b) => a.doc.line - b.doc.line || a.doc.start - b.doc.start);
}

/** The document with one finding fixed: its backticked part replaced so the sentence matches the code. */
export function fixDoc(doc: readonly string[], f: Finding): string[] {
  return doc.map((l, i) => (i + 1 === f.doc.line ? l.slice(0, f.doc.start) + f.fix + l.slice(f.doc.end) : l));
}
