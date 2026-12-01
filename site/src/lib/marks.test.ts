import { test } from "node:test";
import assert from "node:assert/strict";
import { healthMark, urgencyMark, markTone, ringGeometry, splitPath, toneColour } from "./marks.ts";

test("health and urgency words map to their marks", () => {
  assert.equal(healthMark("Up to date"), "up-to-date");
  assert.equal(healthMark("May be out of date"), "may-be-out-of-date");
  assert.equal(healthMark("Kept as a record"), "kept-as-record");
  assert.equal(urgencyMark("Fix now"), "fix-now");
  assert.equal(urgencyMark("Just noting"), "just-noting");
});

test("words outside the vocabulary fail loudly", () => {
  assert.throws(() => healthMark("Fresh"), /not a health word/);
  assert.throws(() => urgencyMark("High"), /not an urgency word/);
});

test("every mark with a state has a tone that has a colour", () => {
  for (const [name, tone] of Object.entries(markTone)) {
    if (tone) assert.match(toneColour(tone), /^var\(--/, name);
  }
});

test("ring geometry matches the design-system preview", () => {
  const g = ringGeometry(56, 64);
  assert.equal(g.r, 25.5);
  assert.equal(g.line, 5);
  assert.equal(g.circumference, 160.22);
  assert.equal(g.arc, 102.54);
  assert.equal(ringGeometry(16, 92).arc, 40.46);
  assert.equal(ringGeometry(28, null).arc, null);
  assert.equal(ringGeometry(28, 140).arc, ringGeometry(28, 100).arc);
});

test("paths split so the file name stays visible", () => {
  assert.deepEqual(splitPath("src/can/parser.c:88"), ["src/can/", "parser.c:88"]);
  assert.deepEqual(splitPath("4c19e02"), ["", "4c19e02"]);
});

test("authority words choose their pill, kinds their tint", async () => {
  const { pillVariantFor, intentFor, isRetired, urgencyTone } = await import("./marks.ts");
  assert.equal(pillVariantFor("Source of truth"), "filled");
  assert.equal(pillVariantFor("Superseded"), "text");
  assert.equal(pillVariantFor("Working notes"), "outline");
  assert.equal(intentFor("Decision"), "decision");
  assert.equal(intentFor("Something new"), "reference");
  assert.equal(isRetired("Superseded"), true);
  assert.equal(isRetired("Source of truth"), false);
  assert.equal(urgencyTone("Fix now"), "urgent");
  assert.equal(urgencyTone("Just noting"), "neutral");
});
