import test from "node:test";
import assert from "node:assert/strict";
import { asProfile, parseEndpoint, submitEarlyAccess, validateEmail } from "./earlyAccess.ts";

const endpoint = "https://example.test/early-access";
type Call = { url: string; init: RequestInit };

function mock(respond: () => Response | Promise<Response>) {
  const calls: Call[] = [];
  const fetchMock = (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return respond();
  }) as unknown as typeof fetch;
  return { calls, fetchMock };
}

test("validateEmail accepts ordinary addresses", () => {
  for (const a of ["name@example.com", " a.b+c@sub.example.co.uk ", "x@y.io"]) assert.equal(validateEmail(a), null, a);
});

test("validateEmail names each failure", () => {
  assert.equal(validateEmail(""), "empty");
  assert.equal(validateEmail("   "), "empty");
  for (const a of ["name", "name@", "@example.com", "name@example", "na me@example.com", "a@@b.com", "a@b..com", "a@b.com."]) {
    assert.equal(validateEmail(a), "invalid", a);
  }
  assert.equal(validateEmail(`${"a".repeat(250)}@b.com`), "invalid");
});

test("parseEndpoint: empty, junk and non-web addresses are closed", () => {
  assert.equal(parseEndpoint(undefined), "");
  assert.equal(parseEndpoint("  "), "");
  assert.equal(parseEndpoint("not a url"), "");
  assert.equal(parseEndpoint("javascript:alert(1)"), "");
  assert.equal(parseEndpoint(" https://example.test/x "), "https://example.test/x");
  assert.equal(parseEndpoint("http://127.0.0.1:8787/"), "http://127.0.0.1:8787/");
});

test("asProfile falls back to none", () => {
  assert.equal(asProfile("developer"), "developer");
  assert.equal(asProfile("plain"), "plain");
  assert.equal(asProfile("wizard"), "none");
  assert.equal(asProfile(undefined), "none");
});

test("success posts JSON {email, profile} and returns the trimmed address", async () => {
  const { calls, fetchMock } = mock(() => new Response("{}", { status: 201 }));
  const out = await submitEarlyAccess({ email: " me@example.com ", profile: "developer" }, { endpoint, fetch: fetchMock, online: true });
  assert.deepEqual(out, { ok: true, email: "me@example.com" });
  assert.equal(calls.length, 1);
  assert.equal(calls[0]!.url, endpoint);
  assert.equal(calls[0]!.init.method, "POST");
  assert.equal((calls[0]!.init.headers as Record<string, string>)["Content-Type"], "application/json");
  assert.deepEqual(JSON.parse(String(calls[0]!.init.body)), { email: "me@example.com", profile: "developer" });
});

test("an unknown or missing profile is sent as none", async () => {
  const { calls, fetchMock } = mock(() => new Response("", { status: 200 }));
  await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: fetchMock, online: true });
  assert.equal(JSON.parse(String(calls[0]!.init.body)).profile, "none");
});

test("empty and invalid addresses never reach the network", async () => {
  const { calls, fetchMock } = mock(() => new Response("", { status: 200 }));
  assert.deepEqual(await submitEarlyAccess({ email: "" }, { endpoint, fetch: fetchMock, online: true }), { ok: false, failure: "empty" });
  assert.deepEqual(await submitEarlyAccess({ email: "nope" }, { endpoint, fetch: fetchMock, online: true }), { ok: false, failure: "invalid" });
  assert.equal(calls.length, 0);
});

test("a filled trap field looks like success and sends nothing", async () => {
  const { calls, fetchMock } = mock(() => new Response("", { status: 200 }));
  const out = await submitEarlyAccess({ email: "bot@example.com", trap: "http://spam" }, { endpoint, fetch: fetchMock, online: true });
  assert.deepEqual(out, { ok: true, email: "bot@example.com" });
  assert.equal(calls.length, 0);
});

test("offline: the browser says so, the request fails, or the server stays silent", async () => {
  const none = mock(() => new Response("", { status: 200 }));
  assert.deepEqual(await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: none.fetchMock, online: false }), { ok: false, failure: "offline" });
  assert.equal(none.calls.length, 0);

  const down = mock(() => Promise.reject(new TypeError("Failed to fetch")));
  assert.deepEqual(await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: down.fetchMock, online: true }), { ok: false, failure: "offline" });

  const slowFetch = ((_u: string, init: RequestInit) =>
    new Promise((_r, reject) => init.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError"))))) as unknown as typeof fetch;
  assert.deepEqual(await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: slowFetch, online: true, timeout: 10 }), { ok: false, failure: "offline" });
});

test("server errors: 500, 503 and 404 are ours; 400 and 422 mean check the address", async () => {
  for (const status of [500, 503, 404]) {
    const { fetchMock } = mock(() => new Response("", { status }));
    assert.deepEqual(await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: fetchMock, online: true }), { ok: false, failure: "server" }, String(status));
  }
  for (const status of [400, 422]) {
    const { fetchMock } = mock(() => new Response("", { status }));
    assert.deepEqual(await submitEarlyAccess({ email: "me@example.com" }, { endpoint, fetch: fetchMock, online: true }), { ok: false, failure: "invalid" }, String(status));
  }
});
