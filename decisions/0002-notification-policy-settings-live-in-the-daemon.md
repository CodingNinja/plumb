# Notification policy settings live in the daemon

Date: 2026-11-28 · By: @conduit

## Decision

notifications.enabled (off until the day-2 offer is accepted), notifications.summary_time (09:00), notifications.summary_only_if_changed, notifications.alerts.{source_of_truth,session_doc_debt,deja_vu} are service-scope daemon settings; notifications.muted is repo-scope. The Mac app writes them via settings.update; the daemon applies all §4.12 caps (an-00, nt-01).

## Why

The daemon posts each event once and owns the caps (one budget across devices), so it must read the switches. App-only preferences stay in UserDefaults.
