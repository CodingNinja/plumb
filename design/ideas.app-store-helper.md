# Idea: a Mac App Store Plumb with an optional helper download

Status: idea (PO, 2026-11-29). This is a fallback, not a plan. Use it only if the Mac App Store version of Plumb
cannot do what Plumb needs inside Apple's sandbox. v1 ships outside the store (Sparkle; seam 35).

## The problem

Apps in the Mac App Store must run in Apple's sandbox. Plumb may need things the sandbox makes hard or forbids:

- reading repositories anywhere on disk and watching them;
- running git;
- keeping a background reader (plumbd) going after the window closes;
- installing the `plumb` command;
- letting agents in other apps talk to Plumb.

Some of these may be possible with entitlements and the user granting a folder. Others may not be, or may not pass
App Review.

## The pattern

Amphetamine, a keep-awake app sold in the Mac App Store, has this shape. The store app stays inside the sandbox.
For the features the sandbox does not allow, it offers a separate free download from its developer: a helper
package the user installs. The helper runs outside the sandbox and the store app talks to it. Users who don't
need those features never install it. (The details of how Amphetamine's helper is built and installed have not
been checked; confirm them before relying on this.)

For Plumb this would mean:

- **The App Store app** holds the interface and everything the sandbox allows, for example the folders the user
  picks.
- **An optional helper** comes from Plumb's own website, signed and notarised. It holds the parts the sandbox
  can't: plumbd with full disk reach and git, the `plumb` command and the agent connection.
- **The app finds the helper** and, when it is installed, uses it for those parts. When it isn't, the app says
  in plain words what the helper adds and offers one clear step to install it. No nagging, and nothing breaks
  without it.

## Why it fits

Plumb already has this seam: the app talks to plumbd through its own protocol over a local socket, and plumbd is
one binary with several modes (seam 25). The helper would be plumbd and the CLI packaged on their own. The app
would keep its version handshake with the daemon (seam 35), so nothing about the protocol changes.

## Questions to weigh, if it is ever needed

- What App Review accepts: an app that points users to an outside download for extra features, and how it may
  word that.
- Whether the sandboxed app alone, using only the folders the user grants, is useful enough to sell by itself.
- Updates: the helper updates itself through its own channel, and the handshake tells the app when the two
  versions don't match.
- Trust: what a non-technical user is told before installing a second piece of software, and how to remove it.
