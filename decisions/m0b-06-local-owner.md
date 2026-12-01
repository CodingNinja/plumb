# m0b-06: the implicit local owner

**Context.** Identity is not built yet (AM1 §6, PO: hardcode the account and plan for now, build so it can be replaced). The welcome and account.get need a principal and an Account.

**Decision.** `server.LocalOwner(display)`: subject_id `user:local`, kind `user`, org_id `local`, scopes `[]`; Account org `{id: local, name: Personal, plan: unlimited}`, billing_state `none`, features `{}` and limits `{}` (the catalogue defines no feature or limit keys yet, so "every feature on, every limit -1" is vacuously true; add the keys there when they exist). display is the OS user name, else "Local owner". `dispatch.LocalOwner` is the Authorizer: that subject holds every permission on org `local` (or no org given) and nobody else holds any.

**Why.** A constant, uid-independent subject id keeps local records portable between machines; the opaque id is what real sign-in will map from.

**Revisit if** identity lands (it replaces both functions), or before any human-only op exists: every local client, including the MCP bridge and the hook, currently authenticates as this human principal (see the handoff's Needs).
