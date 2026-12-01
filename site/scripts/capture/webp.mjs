// node scripts/capture/webp.mjs <raw png folder> <out folder>: turns each window photograph into the WebP the site
// serves, at its captured size (2x), under the gate's 200 KB budget for product screenshots.
import { mkdirSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import sharp from "sharp";

const [from, to] = process.argv.slice(2);
mkdirSync(to, { recursive: true });
const BUDGET = 195 * 1024;
for (const f of readdirSync(from).filter((f) => /^[a-z]+-(light|dark)\.png$/.test(f))) {
  const out = join(to, f.replace(/\.png$/, ".webp"));
  let quality = 86;
  for (;;) {
    await sharp(join(from, f)).webp({ quality, effort: 6, alphaQuality: 90 }).toFile(out);
    if (statSync(out).size <= BUDGET || quality <= 50) break;
    quality -= 6;
  }
  console.log(`${out}: ${(statSync(out).size / 1024).toFixed(0)} KB at quality ${quality}`);
}
