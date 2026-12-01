// The live example's tiny project (BRIEF 8.3): one document, one code file and the list of files in the project.
// The document's sentences are the lead's words from src/copy/demo.ts; the code is sample C source, written here
// because it is part of the model the check reads. The three changes are what a teammate or an AI tool might do.
import { demo } from "../../copy/demo.ts";

export type ChangeId = "rename" | "delete" | "speed";
export const CHANGE_IDS: readonly ChangeId[] = ["rename", "delete", "speed"];
export type Changes = Readonly<Record<ChangeId, boolean>>;
export const NO_CHANGES: Changes = { rename: false, delete: false, speed: false };

/** What the check reads: the document's lines (Markdown, backticks included), the code's lines and the file list. */
export interface Project {
  docPath: string;
  doc: readonly string[];
  codePath: string;
  code: readonly string[];
  files: readonly string[];
}

const SETTINGS = "config/trim.toml";
const BEFORE = { symbol: "parse_packet_v1", value: "10" };
const AFTER = { symbol: "parse_packet_v2", value: "20" };

/** The document as it is written before anything changes: the copy's lines with the code's original names. */
export function initialDoc(): string[] {
  const fill: Record<string, string> = { value: BEFORE.value, symbol: BEFORE.symbol, file: SETTINGS };
  return demo.document.lines.map((l) => l.replace(/\{(\w+)\}/g, (_, k: string) => fill[k] ?? `{${k}}`));
}

/** The code file's lines with the given changes applied. */
export function codeFor(changes: Changes): string[] {
  const symbol = changes.rename ? AFTER.symbol : BEFORE.symbol;
  const value = changes.speed ? AFTER.value : BEFORE.value;
  return [
    `#include "trim.h"`,
    ``,
    `#define POLL_HZ ${value}`,
    ``,
    `int ${symbol}(const char *buf) {`,
    `  return buf[1] << 8 | buf[2];`,
    `}`,
    ``,
    `void gateway_start(void) {`,
    `  every(1000 / POLL_HZ, read_trim);`,
    `}`,
  ];
}

/** The files in the project with the given changes applied. */
export function filesFor(changes: Changes): string[] {
  return [demo.document.path, ...(changes.delete ? [] : [SETTINGS]), demo.code.path, "src/trim.h"];
}

/** The whole project: the document as it now reads, and the code and files after the changes. */
export function projectOf(doc: readonly string[], changes: Changes): Project {
  return { docPath: demo.document.path, doc, codePath: demo.code.path, code: codeFor(changes), files: filesFor(changes) };
}
