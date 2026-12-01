// The seam for accounts and the web portal (BRIEF 8.6). Accounts are closed until PUBLIC_ACCOUNTS_OPEN is "true" at
// build time; while closed, the header shows no sign-in link and /signin and /signup render the closed state.
// No form, password field or provider is built yet.

/** Route paths of the account pages. The portal will live behind these. */
export const accountRoutes = {
  signIn: "/signin",
  signUp: "/signup",
} as const;

/** Reads a build-time flag: only "true", "1" or "yes" (any case, surrounding spaces ignored) turn it on. */
export function parseFlag(value: string | boolean | undefined | null): boolean {
  if (typeof value === "boolean") return value;
  if (value == null) return false;
  return ["true", "1", "yes"].includes(value.trim().toLowerCase());
}

/** True when accounts on this website are open. False by default. */
export const accountsOpen: boolean = parseFlag(import.meta.env?.PUBLIC_ACCOUNTS_OPEN);
