### m0-keychain-identity-lookup · 2026-11-13 · M0 · Find our SecIdentity by certificate bytes, never by label
Context: V21 spike. `SecItemCopyMatching(kSecClassIdentity, kSecAttrLabel: ours)` returned a different, pre-existing identity from the user's login Keychain.
Decision: `SelfSignedIdentity.make` generates the key inside the Keychain with SecKeyCreateRandomKey, adds the certificate, lists identities and picks the one whose certificate DER equals ours. Cleanup removes only items carrying our label. (Adding raw key data with kSecValueData fails on the macOS file Keychain: -25303.)
Why: Using the label would have handed the pairing code someone else's private key; reading certificate bytes touches no other private key.
Revisit if: Apple documents label filtering for identities.
