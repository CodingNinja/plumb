package pipeline

// StoreOverlaysInFull makes p store every snapshot's link resolutions and findings in full, as the default
// snapshot's are: the reference a test compares the overlays' inherited rows against.
func StoreOverlaysInFull(p *Pipeline) { p.storeAll = true }
