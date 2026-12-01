# m2-go-13: volume classification choices

Context: Classify must work without cgo on three OSes, and macOS gives no volumeIsInternal through statfs.

Decision:
- Pure mapping functions (mapping.go, no build tags) hold every rule; one file per OS only gathers raw facts. All rules are tested on every OS.
- macOS external disk = a local, non-boot file system mounted under /Volumes. A second internal disk mounted there is also reported external; the consequence is only that its repositories are treated as possibly offline, which is safe. FUSE types (any name containing "fuse") count as network, so they are polled.
- Linux has no external kind (not asked for); only network magic numbers differ from local.
- Windows cloud-files roots come from the OneDrive, OneDriveConsumer and OneDriveCommercial environment variables; other providers are not detected yet.
- Availability reports a volume offline only when the root sits under a mount convention (/Volumes/x, /mnt/x, /media/u/x, /run/media/u/x, X:\, \\server\share) whose mount point is missing. Any other missing root is not this package's business (the caller sees the missing directory).
- PollingSource drops jobs when 8 are already queued (a queued reconcile covers a newer one), so a slow consumer never blocks the clock.

Why: no cgo (AM1 §4.4), no guessing of product behaviour, never read dataless content (§10.17).

Revisit if: external disks need to be told apart from internal secondary disks (use DiskArbitration in the Swift shell), or other cloud providers on Windows need detecting (CfGetSyncRootInfoByPath).
