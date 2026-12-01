// The terminal listings in src/copy/enterprise-output: real output of the plumb command line, written there by
// scripts/capture/capture.sh. Bundled at build time, so a page fails to build when a listing it names is missing.
const files = import.meta.glob<string>("../copy/enterprise-output/*.txt", { query: "?raw", import: "default", eager: true });

/** A listing's text, exactly as the command printed it (trailing blank lines dropped). */
export function listing(name: string): string {
  const text = files[`../copy/enterprise-output/${name}.txt`];
  if (text === undefined) {
    throw new Error(`Missing listing ${name}: run scripts/capture/capture.sh cli (src/copy/enterprise-output/${name}.txt).`);
  }
  return text.replace(/\s+$/, "");
}
