// Makes the served icons from design-system/assets/plumb-icon-1024.png, each at the size it is shown:
//   public/icons/plumb-{28,56,84}.{png,webp}   the header icon at 1x, 2x and 3x
//   public/icons/plumb-{192,512}.png           the web manifest
//   public/icons/apple-touch-icon.png           180px on the navy ground (iOS fills transparency with black)
//   public/favicon.ico                          32px
// Needs ImageMagick (`magick`) and `cwebp`. Run `npm run icons` when the icon art changes, then commit the output.
import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const src = join(root, "design-system/assets/plumb-icon-1024.png");
const out = join(root, "public/icons");
mkdirSync(out, { recursive: true });

const tokens = JSON.parse(readFileSync(join(root, "design-system/tokens.json"), "utf8"));
const navy = tokens.color.tokens.find((t) => t.name === "brand-navy").value;
const navyHex = typeof navy === "string" ? navy : navy.light;

const run = (cmd, args) => execFileSync(cmd, args, { stdio: ["ignore", "ignore", "inherit"] });
const png = (size, file, extra = []) =>
  run("magick", [src, "-strip", ...extra, "-filter", "Lanczos", "-resize", `${size}x${size}`, "-define", "png:compression-level=9", "-colors", "256", `PNG8:${file}`]);

for (const size of [28, 56, 84]) {
  const file = join(out, `plumb-${size}.png`);
  png(size, file);
  run("magick", [src, "-strip", "-filter", "Lanczos", "-resize", `${size}x${size}`, join(out, `plumb-${size}.tmp.png`)]);
  run("cwebp", ["-quiet", "-q", "90", "-alpha_q", "100", join(out, `plumb-${size}.tmp.png`), "-o", join(out, `plumb-${size}.webp`)]);
  run("rm", [join(out, `plumb-${size}.tmp.png`)]);
}
png(192, join(out, "plumb-192.png"));
png(512, join(out, "plumb-512.png"));
png(180, join(out, "apple-touch-icon.png"), ["-background", navyHex, "-alpha", "remove", "-alpha", "off"]);
run("magick", [src, "-strip", "-filter", "Lanczos", "-resize", "32x32", join(root, "public/favicon.ico")]);

for (const f of ["plumb-28.png", "plumb-28.webp", "plumb-56.webp", "plumb-84.webp", "plumb-192.png", "plumb-512.png", "apple-touch-icon.png"]) {
  console.log(`icons: ${f} ${statSync(join(out, f)).size} bytes`);
}
console.log(`icons: favicon.ico ${statSync(join(root, "public/favicon.ico")).size} bytes`);
