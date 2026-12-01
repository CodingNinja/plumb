# m2-go-17: a backend stream that ends on its own

If the backend closes its events channel while the subscription's context is live, the source emits a ReplayImpossible job (P1), drops replay, and switches to the polling source (same Target) for the rest of the subscription. Close stops the polling subscription too. Tested in TestBackendStreamEndingFallsBackToPolling.
