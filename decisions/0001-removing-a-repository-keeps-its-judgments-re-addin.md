# Removing a repository keeps its judgments; re-adding the same folder brings them back

Date: 2026-11-28 · By: @conduit

## Context

Today Remove deletes the repositories row and re-add mints a new id, orphaning every judgment, while daemon/settings.go claims they re-attach (greenfield readiness T6).

## Decision

Remove keeps a tombstone of the repositories row; Registry.Add reuses the old repo_id when locator or root_path matches. Judgments are never deleted by Remove (an-05).

## Why

The human's judgments are the one input agents cannot fake; losing them silently breaks the product promise. Non-destructive by default, matching the existing code comment.

## Revisit if

If the PO wants Remove to also offer 'delete my judgments' (like Reset Plumb), add it as an explicit tick-box with confirmation.
