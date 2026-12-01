// Read access to design-system/tokens.json for the few places CSS can't reach (theme-color meta, the manifest).
import tokens from "../../design-system/tokens.json";

export type Theme = "light" | "dark" | "light-contrast" | "dark-contrast";

/** The value of a colour token in one theme, e.g. colour("ds-bg-window", "dark"). Throws on an unknown name. */
export function colour(name: string, theme: Theme = "light"): string {
  const t = tokens.color.tokens.find((x) => x.name === name);
  if (!t) throw new Error(`Unknown colour token ${name}`);
  const v = t.value as string | Record<string, string>;
  if (typeof v === "string") {
    const alias = /^\{(.+)\}$/.exec(v);
    return alias?.[1] ? colour(alias[1], theme) : v;
  }
  return v[theme] ?? v.light ?? "";
}
