import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { buildAppcast, latest, notesList, osInWords, parseReleases, sizeInWords } from "./release.ts";

const site = { name: "Plumb", url: "https://plumb.example", description: "Updates for Plumb." };
const sample = parseReleases(JSON.parse(readFileSync(new URL("./release.sample.json", import.meta.url), "utf8")));
const first = sample[0]!;

test("one release gives one item with the Sparkle fields", () => {
  const xml = buildAppcast(sample, site);
  assert.equal(xml.match(/<item>/g)?.length, 1);
  assert.match(xml, /<sparkle:version>100<\/sparkle:version>/);
  assert.match(xml, /<sparkle:shortVersionString>1\.0\.0<\/sparkle:shortVersionString>/);
  assert.match(xml, /<sparkle:minimumSystemVersion>26\.0<\/sparkle:minimumSystemVersion>/);
  assert.match(xml, /<enclosure url="https:\/\/example\.test\/downloads\/Plumb-1\.0\.0\.dmg" length="48234496" type="application\/octet-stream" sparkle:edSignature="[^"]+"\/>/);
  assert.match(xml, /<pubDate>Tue, 01 Dec 2026 12:00:00 \+0000<\/pubDate>/);
});

test("an empty list is a valid feed with no items", () => {
  const xml = buildAppcast(parseReleases([]), site);
  assert.doesNotMatch(xml, /<item>/);
  assert.match(xml, /<\/channel>/);
});

test("a release without an update signature is never published", () => {
  const unsigned = parseReleases([{ ...first, edSignature: "" }]);
  assert.equal(latest(unsigned), undefined);
  assert.doesNotMatch(buildAppcast(unsigned, site), /<item>/);
});

test("the newest signed release is the one offered", () => {
  const older = { ...first, version: "0.9.0", build: "90" };
  assert.equal(latest([first, older])?.version, "1.0.0");
});

test("a broken entry fails with a sentence that names it", () => {
  assert.throws(() => parseReleases([{ ...first, url: "http://x.test/a.dmg" }]), /entry 1.*https/);
  assert.throws(() => parseReleases([{ ...first, length: 0 }]), /length/);
  assert.throws(() => parseReleases({}), /list of releases/);
});

test("text is escaped so notes cannot break the feed", () => {
  const evil = parseReleases([{ ...first, releaseNotes: "Fixes <b>&</b> ]]> done" }]);
  const xml = buildAppcast(evil, site);
  assert.doesNotMatch(xml, /<b>/);
  assert.match(xml, /&lt;b&gt;&amp;&lt;\/b&gt;/);
});

test("plain-word helpers", () => {
  assert.deepEqual(notesList("- One\n\n* Two\nThree"), ["One", "Two", "Three"]);
  assert.equal(sizeInWords(48234496), "46 MB");
  assert.equal(osInWords("26.0"), "26");
  assert.equal(osInWords("26.1"), "26.1");
});
