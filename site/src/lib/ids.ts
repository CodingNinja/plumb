// Ids for aria-describedby and similar links between elements. Unique within a build, so unique within a page.
let n = 0;

/** A fresh id such as "tip-3". */
export function nextId(prefix: string): string {
  n += 1;
  return `${prefix}-${n}`;
}
