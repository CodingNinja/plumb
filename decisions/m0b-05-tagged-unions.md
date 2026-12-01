# m0b-05: subscription payloads are tagged unions derived from x-topics

**Context.** subscribe `params`, the subscribe `snapshot` and sub.event `data` change shape with the topic or the event kind. S17 forbids raw JSON passthrough fields in generated types.

**Decision.**
- A union schema (`TopicParams`, `TopicSnapshot`, `EventData`) declares `x-union: {tag, from}`. Its variants are derived from x-topics (`topics.params`, `topics.snapshot`, `events.data`); its `oneOf` must list the same types, and the tag member's enum (`Topic`, `EventKind`) must list the same tags in the same order. The generator checks all three.
- The tag is a sibling member of the union member, as AM1 5.5 writes it (`{topic, params}`, `{kind, data}`). **SubscribeResult gains `topic`** next to `snapshot` so the result decodes without remembering the request: an additive change to the AM1 5.5 shape `{sub, cursor, snapshot}`.
- Go: the union is a sealed interface implemented by the variant pointer types; the holding struct gets json/v2 MarshalJSONTo/UnmarshalJSONFrom through an unexported wire struct, and Validate checks that the variant matches the tag. An unknown tag is an error wrapping ErrUnknownVariant.
- Swift: the union is an enum with one case per tag plus `unknown(tag)`; the holding struct has no stored tag (it is computed from the union), so the two cannot disagree. Decoding an unknown tag gives `.unknown`; encoding `.unknown` throws.
- TypeScript: the holding type is a discriminated union on the tag.

**Why.** One rule for all three payloads; adding a topic is an x-topics entry plus two enum values, and the checks catch a half-done edit. Swift is the client side, so it tolerates a newer daemon; Go is mostly the server, which should refuse what it cannot handle.

**Revisit if** a payload needs a union whose tag is not a sibling, or a Go client must skip unknown event kinds (it can catch ErrUnknownVariant).
