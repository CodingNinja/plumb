// The releases the download page and the appcast feed are built from. The release script (fp-62b) writes
// src/lib/release.json: a list of releases, newest first. An empty list is fine before the first release.
//
// A release with an empty `edSignature` is not signed with the update key yet. Sparkle would refuse it, so it is
// never published: the page says Plumb isn't ready to download, and the appcast leaves it out.
import data from "./release.json" with { type: "json" };

export interface Release {
  version: string;
  build: string;
  url: string;
  length: number;
  edSignature: string;
  minimumSystemVersion: string;
  /** Release day as YYYY-MM-DD. Optional. */
  date?: string;
  /** One change per line. */
  releaseNotes: string;
}

const STRINGS = ["version", "build", "url", "edSignature", "minimumSystemVersion", "releaseNotes"] as const;

/** Checks the list's shape. Throws a sentence naming the entry and the field, so a broken release fails the build. */
export function parseReleases(raw: unknown): Release[] {
  if (!Array.isArray(raw)) throw new Error("release.json must be a list of releases (use [] before the first release).");
  return raw.map((r, i) => {
    const where = `release.json entry ${i + 1}`;
    if (typeof r !== "object" || r === null) throw new Error(`${where} must be an object.`);
    const e = r as Record<string, unknown>;
    for (const k of STRINGS) if (typeof e[k] !== "string") throw new Error(`${where}: "${k}" must be text.`);
    for (const k of ["version", "build", "url", "minimumSystemVersion"] as const) {
      if ((e[k] as string).trim() === "") throw new Error(`${where}: "${k}" is empty.`);
    }
    if (!/^https:\/\//.test(e.url as string)) throw new Error(`${where}: "url" must start with https://.`);
    if (typeof e.length !== "number" || !Number.isInteger(e.length) || e.length <= 0) throw new Error(`${where}: "length" must be the file size in bytes.`);
    if (e.date !== undefined && (typeof e.date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(e.date))) throw new Error(`${where}: "date" must look like 2026-12-01.`);
    return e as unknown as Release;
  });
}

export const isSigned = (r: Release): boolean => r.edSignature.trim() !== "";

/** The releases people may be given: signed ones only, in the order written (newest first). */
export function publishable(all: Release[]): Release[] {
  return all.filter(isSigned);
}

/** The newest publishable release, or undefined before the first one. */
export function latest(all: Release[]): Release | undefined {
  return publishable(all)[0];
}

/** The release notes as a list of changes: one per non-empty line, a leading "- " dropped. */
export function notesList(notes: string): string[] {
  return notes
    .split(/\r?\n/)
    .map((l) => l.replace(/^\s*[-*]\s+/, "").trim())
    .filter(Boolean);
}

/** A file size in plain words: "46 MB". */
export function sizeInWords(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${Math.round(bytes / (1024 * 1024))} MB`;
}

/** "26.0" -> "26"; "26.1" stays. The page says "macOS 26", not "macOS 26.0". */
export function osInWords(v: string): string {
  return v.replace(/(\.0+)+$/, "");
}

const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

function pubDate(date: string): string {
  return new Date(`${date}T12:00:00Z`).toUTCString().replace("GMT", "+0000");
}

/** The Sparkle appcast: an RSS feed with the sparkle: namespace, one <item> per publishable release. */
export function buildAppcast(all: Release[], site: { name: string; url: string; description: string }): string {
  const items = publishable(all).map((r) => {
    const notes = `<ul>${notesList(r.releaseNotes).map((n) => `<li>${esc(n)}</li>`).join("")}</ul>`;
    return [
      "    <item>",
      `      <title>${esc(`${site.name} ${r.version}`)}</title>`,
      r.date ? `      <pubDate>${pubDate(r.date)}</pubDate>` : "",
      `      <sparkle:version>${esc(r.build)}</sparkle:version>`,
      `      <sparkle:shortVersionString>${esc(r.version)}</sparkle:shortVersionString>`,
      `      <sparkle:minimumSystemVersion>${esc(r.minimumSystemVersion)}</sparkle:minimumSystemVersion>`,
      `      <description><![CDATA[${notes.replace(/\]\]>/g, "]]]]><![CDATA[>")}]]></description>`,
      `      <enclosure url="${esc(r.url)}" length="${r.length}" type="application/octet-stream" sparkle:edSignature="${esc(r.edSignature)}"/>`,
      "    </item>",
    ].filter(Boolean).join("\n");
  });
  return [
    `<?xml version="1.0" encoding="UTF-8"?>`,
    `<rss version="2.0" xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle">`,
    `  <channel>`,
    `    <title>${esc(site.name)}</title>`,
    `    <link>${esc(site.url)}</link>`,
    `    <description>${esc(site.description)}</description>`,
    `    <language>en</language>`,
    ...items,
    `  </channel>`,
    `</rss>`,
    ``,
  ].join("\n");
}

/** What the site is built from. Fails the build if release.json is malformed. */
export const releases: Release[] = parseReleases(data);
