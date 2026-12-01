import { test } from "node:test";
import assert from "node:assert/strict";
import { check, fixDoc, type Finding } from "./check.ts";
import { added, open, reconcile, type Row } from "./list.ts";
import { NO_CHANGES, initialDoc, projectOf } from "./project.ts";

// "Fix soon" for function and file, "Worth fixing" for the number (src/copy/demo.ts).
const rank = (f: Finding) => (f.kind === "value" ? 1 : 0);
const all = { rename: true, delete: true, speed: true };
const keys = (rows: Row[]) => rows.map((r) => (r.type === "finding" ? r.finding.id : `fixed:${r.was.id}`));

test("new findings go in by urgency, then by document line", () => {
  const rows = reconcile([], check(projectOf(initialDoc(), all)), rank, 1);
  assert.deepEqual(keys(rows), ["symbol:2", "file:3", "value:1"]);
});

test("a fixed finding is replaced in place; the others keep their places", () => {
  const doc = initialDoc();
  const first = reconcile([], check(projectOf(doc, all)), rank, 1);
  const file = check(projectOf(doc, all)).find((f) => f.kind === "file");
  assert.ok(file);
  const after = reconcile(first, check(projectOf(fixDoc(doc, file), all)), rank, 2);
  assert.deepEqual(keys(after), ["symbol:2", "fixed:file:3", "value:1"]);
  assert.equal(open(after).length, 2);
});

test("a finding that appears next to a fixed line goes in by urgency", () => {
  const doc = initialDoc();
  const one = reconcile([], check(projectOf(doc, { ...NO_CHANGES, delete: true })), rank, 1);
  const file = one[0]?.type === "finding" ? one[0].finding : undefined;
  assert.ok(file);
  const fixed = reconcile(one, check(projectOf(fixDoc(doc, file), { ...NO_CHANGES, delete: true })), rank, 2);
  const more = reconcile(fixed, check(projectOf(fixDoc(doc, file), { ...NO_CHANGES, delete: true, speed: true, rename: true })), rank, 3);
  assert.deepEqual(keys(more), ["fixed:file:3", "symbol:2", "value:1"]);
  assert.deepEqual(added(fixed, check(projectOf(fixDoc(doc, file), { ...NO_CHANGES, speed: true }))).map((f) => f.id), ["value:1"]);
});

test("undoing a change closes its card the same way a fix does", () => {
  const rows = reconcile([], check(projectOf(initialDoc(), { ...NO_CHANGES, speed: true })), rank, 1);
  const back = reconcile(rows, check(projectOf(initialDoc(), NO_CHANGES)), rank, 2);
  assert.deepEqual(keys(back), ["fixed:value:1"]);
  assert.equal(open(back).length, 0);
});

test("a finding that is still true keeps its key, and is updated", () => {
  const rows = reconcile([], check(projectOf(initialDoc(), all)), rank, 1);
  const again = reconcile(rows, check(projectOf(initialDoc(), all)), rank, 2);
  assert.deepEqual(again.map((r) => r.key), rows.map((r) => r.key));
});
