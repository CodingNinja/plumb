package server

import (
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// The implicit local owner (AM1 §6.1, v1). Identity is not built yet: whoever passes the local door's peer uid check
// is this principal, on the mock "Personal" team with every feature on and no limits. Records store only these
// opaque ids, so real sign-in later needs no data migration.
const (
	LocalSubjectID = "user:local"
	LocalOrgID     = "local"
	LocalOrgName   = "Personal"
	LocalPlan      = "unlimited"
)

// LocalOwner returns the local owner's principal and Account; display is the name to show (the OS user name).
func LocalOwner(display string) (gen.Principal, gen.Account) {
	p := gen.Principal{
		SubjectID: LocalSubjectID,
		Kind:      gen.PrincipalKindUser,
		Display:   display,
		OrgID:     LocalOrgID,
		Scopes:    []string{},
	}
	a := gen.Account{
		SubjectID:    LocalSubjectID,
		Display:      display,
		Org:          gen.AccountOrg{ID: LocalOrgID, Name: LocalOrgName, Plan: LocalPlan},
		Features:     map[string]bool{},  // the catalogue defines no feature keys yet; every one will be on
		Limits:       map[string]int64{}, // likewise no limit keys yet; every one will be -1 (unlimited)
		BillingState: gen.BillingStateNone,
	}
	return p, a
}

// The agent principal of the local door (AM1 §6.1, APP_DESIGN 15.3 #10): the plumb mcp bridge connects as the
// owner's own uid, so the door cannot tell it apart by credential; its hello's client.name lowers it to an agent
// acting for the owner, with only repo:read. A client can lower its rights this way, never raise them.
const LocalAgentSubjectID = "agent:" + gen.MCPBridgeClientName

// LocalAgent returns the agent principal acting for owner, as the MCP bridge's sessions get it.
func LocalAgent(owner *gen.Principal) gen.Principal {
	return gen.Principal{
		SubjectID: LocalAgentSubjectID,
		Kind:      gen.PrincipalKindAgent,
		Display:   gen.MCPBridgeClientName,
		OrgID:     owner.OrgID,
		ActingFor: owner.SubjectID,
		Scopes:    []string{string(gen.PermissionRepoRead)},
	}
}

// LocalAuthorizer is the local door's Authorizer: the local owner holds every permission on the local org, and an
// agent acting for them holds its scopes (dispatch.LocalOwner). It also implements session.ClientPrincipals, so a
// session.hello from the MCP bridge gets LocalAgent before the welcome.
func LocalAuthorizer() dispatch.Authorizer {
	return localAuthorizer{dispatch.LocalOwner{SubjectID: LocalSubjectID, OrgID: LocalOrgID}}
}

type localAuthorizer struct{ dispatch.LocalOwner }

var _ session.ClientPrincipals = localAuthorizer{}

// PrincipalFor implements session.ClientPrincipals.
func (localAuthorizer) PrincipalFor(door *gen.Principal, client gen.ClientInfo) gen.Principal {
	if client.Name == gen.MCPBridgeClientName && door.Kind == gen.PrincipalKindUser && door.SubjectID == LocalSubjectID {
		return LocalAgent(door)
	}
	return *door
}
