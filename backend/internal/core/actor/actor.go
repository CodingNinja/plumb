// Package actor holds identity values only (AM1 §6.1, §6.2): opaque org and subject ids and who acted. Identity
// itself (Authenticator, Authorizer, Entitlements) is delegated to internal/identity and an external system later;
// Plumb stores these identifiers and nothing else about people or teams.
package actor

// OrgID is an organisation's opaque id from the identity system. Rows that belong to an org (repositories, ledger
// judgments) carry it.
type OrgID string

// SubjectID is a principal's opaque id from the identity system (the Principal's subject_id). Ledger rows record it
// as actor_id; personal state is keyed by it.
type SubjectID string

// The implicit local owner (AM1 §6.1, v1). These are constants, never the OS uid, because ledger rows keep them
// forever and must survive a new machine or an export and import. They equal internal/server's LocalOrgID and
// LocalSubjectID.
const (
	LocalOrg     OrgID     = "local"
	LocalSubject SubjectID = "user:local"
)

// Kind says what made a change: a person at the Mac, the companion app, or a coding agent.
type Kind string

// The actor kinds.
const (
	Human     Kind = "human"
	Companion Kind = "companion"
	Agent     Kind = "agent"
)

// Valid reports whether k is one of the known kinds.
func (k Kind) Valid() bool {
	switch k {
	case Human, Companion, Agent:
		return true
	default:
		return false
	}
}

// Actor is who did something, as stored on a row: the org it was done in, the subject that did it, and its kind.
type Actor struct {
	Org     OrgID
	Subject SubjectID
	Kind    Kind
}

// LocalOwner is the local owner acting directly (v1's only human actor).
func LocalOwner() Actor {
	return Actor{Org: LocalOrg, Subject: LocalSubject, Kind: Human}
}
