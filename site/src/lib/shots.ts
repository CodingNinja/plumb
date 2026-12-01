// The product screenshots in public/enterprise/shots (window photographs of the real app, made by
// scripts/capture/capture.sh): their pixel size, read from the WebP header at build time so every <img> carries its
// real width and height.
import { readFileSync } from "node:fs";
import { join } from "node:path";

// The build runs from site/ (npm scripts), where public/ is.
const dir = join(process.cwd(), "public/enterprise/shots") + "/";

/** Width and height of a lossy, lossless or extended WebP. */
export function webpSize(b: Uint8Array): { width: number; height: number } {
  const tag = String.fromCharCode(b[12]!, b[13]!, b[14]!, b[15]!);
  const u16 = (i: number) => b[i]! | (b[i + 1]! << 8);
  const u24 = (i: number) => b[i]! | (b[i + 1]! << 8) | (b[i + 2]! << 16);
  if (tag === "VP8 ") return { width: u16(26) & 0x3fff, height: u16(28) & 0x3fff };
  if (tag === "VP8L") {
    const v = b[21]! | (b[22]! << 8) | (b[23]! << 16) | (b[24]! << 24);
    return { width: (v & 0x3fff) + 1, height: ((v >> 14) & 0x3fff) + 1 };
  }
  if (tag === "VP8X") return { width: u24(24) + 1, height: u24(27) + 1 };
  throw new Error(`Not a WebP image (${tag})`);
}

export interface Shot { name: string; light: string; dark: string; width: number; height: number }

/** A screenshot by name; fails the build if the capture script hasn't made it. */
export function shot(name: string): Shot {
  const file = `${dir}${name}-light.webp`;
  let size;
  try {
    size = webpSize(readFileSync(file));
  } catch {
    throw new Error(`Missing screenshot ${name}: run scripts/capture/capture.sh (public/enterprise/shots/${name}-light.webp).`);
  }
  return { name, light: `/enterprise/shots/${name}-light.webp`, dark: `/enterprise/shots/${name}-dark.webp`, ...size };
}
