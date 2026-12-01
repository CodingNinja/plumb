### m0-ios-simulator-signing · 2026-11-13 · M0 · Simulator builds are ad-hoc signed, not unsigned
Context: §8.7/§8.9 use CODE_SIGNING_ALLOWED=NO when no team is configured. V44 and V45 ask what the Keychain does there.
Decision: With no DEVELOPMENT_TEAM, `make test-ios` builds with CODE_SIGN_IDENTITY=- CODE_SIGNING_ALLOWED=YES CODE_SIGNING_REQUIRED=YES.
Why: Evidence: unsigned simulator build gives errSecMissingEntitlement -34018 for a data-protection Keychain item (the SecIdentity spike failed); the ad-hoc signed build passes all 3 iOS tests. The App Group (V45) is still unverified and belongs to M10.
Revisit if: a team is configured (then normal development signing applies).
