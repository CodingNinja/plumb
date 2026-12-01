# Pinned tooling (APP_DESIGN §8.9). `make doctor` checks the versions below.
brew "xcodegen"
brew "xcbeautify"
brew "swiftformat"
# git >= 2.45 is recommended (GIT_NO_LAZY_FETCH). Only installed when the system git is older: see `make doctor`.
brew "go" # bootstrap only: backend/go.mod's toolchain line fetches the pinned Go (decisions/m0b-01-dependency-versions.md)
brew "coreutils"   # gtimeout: time limit on swift test (Makefile SWIFT_TEST_TIMEOUT)
