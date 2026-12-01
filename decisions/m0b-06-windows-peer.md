# m0b-06: the local door on Windows

**Context.** AM1 §5.1: on Windows the AF_UNIX socket has no peer credentials; its ACL guards it.

**Decision.** `CheckPeerUID` accepts every peer on Windows, and `Listen` does not chmod there. The socket file inherits the ACL of its directory, which under the user's profile data directory admits only that user and administrators. Platforms other than macOS, Linux and Windows fail closed (every peer refused with 4401).

**Why.** Windows core tests run from M12 (AM1 §9); until then the build only has to compile and be safe by default.

**Revisit if** the data directory can live outside the user's profile on Windows, or at M12: set an explicit owner-only DACL on the run directory and test it there.
