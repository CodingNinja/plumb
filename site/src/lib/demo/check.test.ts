import { test } from "node:test";
import assert from "node:assert/strict";
import { check, definedConstants, definedFunctions, distance, fixDoc, segments, type Finding } from "./check.ts";
import { CHANGE_IDS, NO_CHANGES, codeFor, filesFor, initialDoc, projectOf, type ChangeId, type Changes } from "./project.ts";

const KIND: Record<ChangeId, Finding["kind"]> = { rename: "symbol", delete: "file", speed: "value" };

/** Every combination of the three changes: 8 of them. */
const combos: Changes[] = Array.from({ length: 8 }, (_, n) => ({ rename: !!(n & 1), delete: !!(n & 2), speed: !!(n & 4) }));
const label = (c: Changes) => CHANGE_IDS.filter((id) => c[id]).join("+") || "none";

/** Fixes every finding in the document, one at a time, re-checking after each (what the visitor does). */
function fixAll(doc: readonly string[], changes: Changes): string[] {
  let d = [...doc];
  for (let guard = 0; guard < 5; guard++) {
    const f = check(projectOf(d, changes))[0];
    if (!f) return d;
    d = fixDoc(d, f);
  }
  throw new Error("fixing did not converge");
}

test("the untouched project is up to date", () => {
  assert.deepEqual(check(projectOf(initialDoc(), NO_CHANGES)), []);
});

test("the document reads as the copy's sentences with the code's names", () => {
  assert.deepEqual(initialDoc(), [
    "The gateway reads the trim sensor at `POLL_HZ` = `10` times a second.",
    "Each reading is decoded by `parse_packet_v1()`.",
    "Settings live in `config/trim.toml`.",
  ]);
});

for (const c of combos) {
  test(`changes ${label(c)}: one finding per change, in document order`, () => {
    const found = check(projectOf(initialDoc(), c));
    const want = (["speed", "rename", "delete"] as const).filter((id) => c[id]).map((id) => KIND[id]);
    assert.deepEqual(found.map((f) => f.kind), want);
  });

  test(`changes ${label(c)}: fixing the document clears every finding`, () => {
    const fixed = fixAll(initialDoc(), c);
    assert.deepEqual(check(projectOf(fixed, c)), []);
  });

  test(`changes ${label(c)}: fixing, then undoing the changes, finds the document out of step the other way`, () => {
    const fixed = fixAll(initialDoc(), c);
    const back = check(projectOf(fixed, NO_CHANGES));
    // Deleting a file and putting it back leaves the fixed sentence true: it points at the code file, which exists.
    const want = (["speed", "rename"] as const).filter((id) => c[id]).map((id) => KIND[id]);
    assert.deepEqual(back.map((f) => f.kind), want);
    assert.deepEqual(check(projectOf(fixAll(fixed, NO_CHANGES), NO_CHANGES)), []);
  });
}

test("rename: the evidence is the document line and the closest function in the code", () => {
  const [f] = check(projectOf(initialDoc(), { ...NO_CHANGES, rename: true }));
  assert.ok(f);
  assert.equal(f.id, "symbol:2");
  assert.equal(f.said, "parse_packet_v1");
  assert.equal(f.actual, "parse_packet_v2");
  const doc = initialDoc()[1] ?? "";
  assert.equal(doc.slice(f.doc.start, f.doc.end), "parse_packet_v1()");
  assert.ok(f.code);
  const code = codeFor({ ...NO_CHANGES, rename: true })[f.code.line - 1] ?? "";
  assert.equal(code.slice(f.code.start, f.code.end), "parse_packet_v2");
  assert.equal(f.fix, "parse_packet_v2()");
  assert.equal(fixDoc(initialDoc(), f)[1], "Each reading is decoded by `parse_packet_v2()`.");
});

test("delete: the evidence is the document line and that the file is missing", () => {
  const [f] = check(projectOf(initialDoc(), { ...NO_CHANGES, delete: true }));
  assert.ok(f);
  assert.equal(f.id, "file:3");
  assert.equal(f.said, "config/trim.toml");
  assert.equal(f.code, undefined);
  assert.equal(f.actual, undefined);
  assert.equal(fixDoc(initialDoc(), f)[2], "Settings live in `src/gateway.c`.");
  assert.ok(!filesFor({ ...NO_CHANGES, delete: true }).includes("config/trim.toml"));
});

test("speed: the evidence is the document line and the constant's line in the code", () => {
  const [f] = check(projectOf(initialDoc(), { ...NO_CHANGES, speed: true }));
  assert.ok(f);
  assert.equal(f.id, "value:1");
  assert.equal(f.said, "10");
  assert.equal(f.actual, "20");
  assert.ok(f.code);
  const code = codeFor({ ...NO_CHANGES, speed: true })[f.code.line - 1] ?? "";
  assert.equal(code, "#define POLL_HZ 20");
  assert.equal(code.slice(f.code.start, f.code.end), "20");
  assert.equal(fixDoc(initialDoc(), f)[0], "The gateway reads the trim sensor at `POLL_HZ` = `20` times a second.");
});

test("the check reads the document, not the buttons: any sentence is checked", () => {
  const doc = ["Start with `gateway_start()`.", "Run `missing_fn()` next.", "See `src/trim.h` and `docs/none.md`.", "`POLL_HZ` = `10` and `MAX_TRIES` = `3`."];
  const found = check(projectOf(doc, NO_CHANGES));
  assert.deepEqual(found.map((f) => f.id), ["symbol:2", "file:3"]);
  assert.equal(found[1]?.said, "docs/none.md");
});

test("a mention with no function anywhere in the code still counts, with nothing closer to offer", () => {
  const p = { ...projectOf(["Call `go()`."], NO_CHANGES), code: ["#define POLL_HZ 10"] };
  const [f] = check(p);
  assert.ok(f);
  assert.equal(f.kind, "symbol");
  assert.equal(f.actual, undefined);
  assert.equal(f.code, undefined);
});

test("segments keep the offsets of the raw line", () => {
  const s = segments("a `b` c `dd`");
  assert.deepEqual(s.map((x) => [x.text, x.code, x.start, x.end]), [["a ", false, 0, 2], ["b", true, 3, 4], [" c ", false, 5, 8], ["dd", true, 9, 11]]);
});

test("the code's functions and constants are found where they are written", () => {
  const code = codeFor(NO_CHANGES);
  assert.deepEqual(definedFunctions(code).map((f) => f.name), ["parse_packet_v1", "gateway_start"]);
  assert.equal(definedConstants(code).get("POLL_HZ")?.value, "10");
  assert.equal(definedConstants(["static const int LIMIT = 4;"]).get("LIMIT")?.value, "4");
  assert.deepEqual(definedFunctions(["  if (x) {", "} else {", "  every(1, f);"]), []);
});

test("edit distance", () => {
  assert.equal(distance("parse_packet_v1", "parse_packet_v2"), 1);
  assert.equal(distance("", "abc"), 3);
  assert.equal(distance("kitten", "sitting"), 3);
});
