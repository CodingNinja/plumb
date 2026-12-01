import { test } from "node:test";
import assert from "node:assert/strict";
import { accountRoutes, accountsOpen, parseFlag } from "./auth.ts";

test("accounts are closed unless the flag says otherwise", () => {
  assert.equal(accountsOpen, false);
});

test("only clear yes values open accounts", () => {
  for (const v of ["true", "TRUE", " 1 ", "yes", true]) assert.equal(parseFlag(v), true, String(v));
  for (const v of ["", "false", "0", "no", "open", undefined, null, false]) assert.equal(parseFlag(v), false, String(v));
});

test("the account routes are the two portal pages", () => {
  assert.deepEqual(accountRoutes, { signIn: "/signin", signUp: "/signup" });
});
