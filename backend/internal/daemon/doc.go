// Package daemon is plumbd's runtime (AM1 §3, S25): it opens the data directory's stores once, keeps the repository
// registry over the ledger, and runs one RepoRuntime per registered repository. A RepoRuntime reads its repository
// only through a read-only repo.Full (S27), owns that repository's index file and pipeline, and runs pipeline jobs
// one at a time from a bounded queue on one goroutine; the stores' lanes serialise the writes (S31). Daemon and
// RepoRuntime implement kit.Runtime and kit.Repo, which the service's handlers use.
//
// plumbd is the only writer of every database, and it never writes under a repository root: the data directory may
// not lie inside a registered repository (Open and Register refuse it), git runs through the runner pool, which sets
// GIT_NO_LAZY_FETCH=1 and GIT_OPTIONAL_LOCKS=0, and nothing here opens a network connection.
package daemon
