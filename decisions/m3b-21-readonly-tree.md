# m3b-21: fixtree read-only enforcement

Context: contentfix says fixtures are "opened through os.Root and only read", but an os.Root can write.
Decision: fixtree.Tree keeps the root unexported and exposes OpenFile, which rejects any flag but O_RDONLY with fs.ErrPermission, plus ReadFile and Files. Locating goes through testsupport.Fixture only.
Why: a test that tries to modify a shared fixture fails loudly instead of corrupting the working tree.
Revisit if: a check needs a mutable copy (use testsupport.Sandbox, not this package).
