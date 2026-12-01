# Public domain is plumb.dmann.dev, one setting

Date: 2026-11-28 · By: @pm

## Decision

Until the PO says otherwise every public domain (site URL, Help page, appcast/download URLs, feedback mail domain) is plumb.dmann.dev, read from ONE config value: config/public-site.json {"domain": "plumb.dmann.dev"}. The site (site/src/copy/site.ts) imports it; the Mac app gets it through one build setting PLUMB_PUBLIC_DOMAIN in clients/apple/project.yml -> Info.plist key PlumbPublicDomain, read once in HelpLinks. No other file hard-codes the domain. Feedback address = feedback@<domain>, flagged in handoff as not yet a real mailbox. There is NO Developer ID and NO Sparkle key yet: build the pipelines with ad-hoc signing and an empty-key placeholder that refuses to publish an update, say so plainly, and do not ask again before the final gate. The Go module path plumb.app/backend is a code identifier, not a domain: never change it.

## Why

PO 2026-11-28: 'use plumb.dmann.dev for any domain for now, make it a single config option in our code. No developer id or sparkle key yet'.
