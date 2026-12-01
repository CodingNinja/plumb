// The early-access request (BRIEF 8.6): validate an address, post {email, profile} as JSON to the build-time
// endpoint, and say what happened as one of a few outcomes the form words from src/copy/earlyAccess.ts.
// Plain TypeScript with no framework, so it is unit-tested with a mocked fetch.

export type Profile = "none" | "developer" | "plain";
export const profiles: readonly Profile[] = ["none", "developer", "plain"];

/** Why a request did not go through. Each maps to one sentence in the copy's `errors`. */
export type Failure = "empty" | "invalid" | "offline" | "server";

export type Outcome = { ok: true; email: string } | { ok: false; failure: Failure };

/** Where the form posts, from PUBLIC_EARLY_ACCESS_ENDPOINT at build time. Empty: the page shows its closed state. */
export function parseEndpoint(value: string | undefined | null): string {
  const v = (value ?? "").trim();
  if (!v) return "";
  try {
    const u = new URL(v);
    return u.protocol === "https:" || u.protocol === "http:" ? u.href : "";
  } catch {
    return "";
  }
}

export const earlyAccessEndpoint: string = parseEndpoint(import.meta.env?.PUBLIC_EARLY_ACCESS_ENDPOINT);

// One "@", something before it, a dot-separated domain after it, no spaces: what a person means by an address.
// The server has the last word; this only catches typos.
const SHAPE = /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/;

/** null when the address is acceptable. */
export function validateEmail(value: string): "empty" | "invalid" | null {
  const v = value.trim();
  if (!v) return "empty";
  return SHAPE.test(v) && v.length <= 254 ? null : "invalid";
}

export function asProfile(value: unknown): Profile {
  return profiles.includes(value as Profile) ? (value as Profile) : "none";
}

export interface Request {
  email: string;
  profile?: string;
  /** The hidden trap field. Real visitors never fill it in. */
  trap?: string;
}

export interface Options {
  endpoint: string;
  fetch?: typeof fetch;
  /** Milliseconds before a silent server counts as unreachable. */
  timeout?: number;
  /** Whether the browser says it is online; defaults to navigator.onLine where there is one. */
  online?: boolean;
}

/** Posts the request and reports the outcome. Never throws. */
export async function submitEarlyAccess(req: Request, opts: Options): Promise<Outcome> {
  const email = req.email.trim();
  const bad = validateEmail(email);
  if (bad) return { ok: false, failure: bad };
  // A filled trap field is a script, not a person: say "done" and send nothing.
  if (req.trap && req.trap.trim()) return { ok: true, email };

  const online = opts.online ?? (typeof navigator === "undefined" ? true : navigator.onLine);
  if (!online) return { ok: false, failure: "offline" };

  const doFetch = opts.fetch ?? globalThis.fetch;
  const controller = typeof AbortController === "undefined" ? undefined : new AbortController();
  const timer = controller ? setTimeout(() => controller.abort(), opts.timeout ?? 15000) : undefined;
  try {
    const res = await doFetch(opts.endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify({ email, profile: asProfile(req.profile) }),
      signal: controller?.signal,
    });
    if (res.ok) return { ok: true, email };
    // The server read the address and said no: that is a typo to fix, not an outage.
    if (res.status === 400 || res.status === 422) return { ok: false, failure: "invalid" };
    return { ok: false, failure: "server" };
  } catch {
    return { ok: false, failure: "offline" };
  } finally {
    if (timer) clearTimeout(timer);
  }
}
