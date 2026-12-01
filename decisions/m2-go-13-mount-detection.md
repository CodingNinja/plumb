# m2-go-13: mount detection for Availability

Context: an unmounted volume often leaves an empty mount-point directory (Linux /mnt, /run/media; sometimes /Volumes), so existence alone reported Present.

Decision: on unix a mount point counts as mounted when its st_dev differs from its parent's, or when it is a non-empty directory (covers bind mounts, which share the parent's device). Only an empty same-device directory is offline. Windows keeps the existence check (an unmounted drive or share does not stat). The pure mapper stays injected and tested; a test covers the leftover empty directory.

Why: never report a missing volume as Present, which would let a reconcile treat files as gone (§10.1).

Revisit if: a legitimately empty directory on the same device as its parent is used as a repo volume root (it would read offline; the mount prefix is /Volumes/x, /media/..., /mnt/..., so this is unlikely).
