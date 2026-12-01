# m0b-08: detecting a stale daemon, and restarting it by registering again

**Context.** The Mac app must restart plumbd when an update has changed the versions (AM1 §3). The handshake carries `server.version`, but the Swift client (m0b-07) is being built in parallel and the app has no client yet.

**Decision.**
- Detect staleness without the protocol. DaemonController gets the serving pid from the socket (`LOCAL_PEERPID`) and the device and inode of the pid's executable mapping (`proc_pidinfo` PROC_PIDREGIONPATHINFO). If they differ from the bundled helper file's, the app replaced the file under the daemon and the daemon is stale. Modification dates are not used: Sparkle's unzip, ditto and a Finder drag all preserve the build's mtime, so a daemon launched at login would look newer than an updated helper.
- Restart by `unregister()` then `register()`, not by SIGTERM. A SIGTERM'd job under `KeepAlive` is respawned by launchd with the registration's old launch constraint, which fails in exactly the same way (seen in the first experiment).
- If nothing serves the socket within 5 s, register again once. This is the path that brings the daemon back on the app's second launch after an update.

**Why.** It works today with no client and no new protocol op, and it catches a replacement that installs a new file (rename, copy or unzip), the way every real update path does. An in-place overwrite of the same inode is not detected; the build script never does that. Comparing versions in the handshake stays the primary check once the client exists; it should call the same `restart`.

**Revisit if** the app gets PlumbClient (M7): compare `welcome.server.version` with `CFBundleShortVersionString+CFBundleVersion` and `restart` on mismatch. Also revisit when a Developer ID plus Sparkle test shows whether the first-launch gap in V58 exists for shipped builds. If it does, a human picks the mitigation (handoff, "Waiting on a human").
