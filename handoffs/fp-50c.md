# fp-50c: remote images and link checks only with consent

Audit (Reader: PlumbRender, mac Features/Reader): no URLSession, AsyncImage or NSImage(contentsOf:) anywhere. Remote images are never fetched; PlumbRender draws alt text + "not loaded" when the daemon sets `remoteBlocked` (backend render honours `privacy.remote_images`). No link checker exists in v1, so `privacy.link_checking` is a documented no-op.

Done: `RemoteImageConsent.mayFetch` / `placeholder` gate in mac Reader/Content; any future loader must call it first.
Not done: no image loader exists to wire it to (v1 has none); nothing wired to the placeholder in PlumbRender (another package; its existing text already covers it).
