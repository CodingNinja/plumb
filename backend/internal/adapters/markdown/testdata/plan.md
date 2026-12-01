---
title: Gateway plan
status: draft
---

# Gateway plan

The gateway reads `config/gateway.yaml` and listens on port 8080. It should
probably retry three times. See [the design](design.md#retries) and
[missing](nowhere/none.md).

## Tasks

- [x] Write the spec for `GET /health`
- [ ] Build `make gateway`
- [ ] Ship v1.2.0

## Open questions

Maybe we could cache responses? The timeout is 30 seconds.
