# fp-54d
Done: WakeSource (SystemWakeSource = NSWorkspace.didWakeNotification, ManualWakeSource for tests) in DeviceSignals.swift; OnDeviceAIWorker re-reads at wake, then after 2/5/10/20/30 s until the model is ready, and reports to plumbd on change. OnDeviceAIWorker.live uses the system source, so the app needs no change.
Not done: no tests (PO 2026-11-30); not tried by hand.
