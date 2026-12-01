package families

import "plumb.app/backend/internal/engines/engine"

// The two edge rules. Both are edge-only (no finding), so they have no catalogue entry and appear only in the
// engine's Spec.Rules. The cluster kind is stored in the evidence detail (Detail.ClusterKind).
var (
	RuleVersion   = engine.MustRuleID("families.version@1")
	RuleSameTopic = engine.MustRuleID("families.same_topic@1")
)

// The cluster kinds, the values of topic_clusters.kind and of Detail.ClusterKind.
const (
	KindVersionFamily = "version_family"
	KindSameTopic     = "same_topic"
)

// The roles of a member in Detail.Members, the values of topic_cluster_members.role the authority engine maps them to.
const (
	RoleCanonical  = "canonical"
	RoleSuperseded = "superseded_candidate"
)

// The thresholds of §10.5, one constant each (UI copy references the constants).
const (
	// TopicRefJaccard is the Jaccard of two documents' outbound reference sets from which they are the same topic.
	TopicRefJaccard = 0.6
	// TopicHeadingCosine is the cosine of their heading-term vectors from which they are the same topic.
	TopicHeadingCosine = 0.5
	// MinHeadingTermLen is the shortest heading word that counts as a term.
	MinHeadingTermLen = 3
	// MinFamilySize is the fewest documents of a version family.
	MinFamilySize = 2
	// VersionConfidence is the confidence of a version-family edge: equal stems in one directory are structural
	// evidence, not proof of supersession.
	VersionConfidence = 0.8
	// MaxBucket is the largest set of documents sharing one referenced target that is paired for same-topic
	// candidates: a target shared by more documents (a README everyone links) says nothing about topic and would make
	// the pairing quadratic. Stats counts the buckets skipped.
	MaxBucket = 200
	// MaxListed bounds the member list of a version-family edge's evidence detail.
	MaxListed = 50
)

// Rules returns the catalogue entries of the engine: none, both rules are edge-only.
func Rules() []engine.Rule { return nil }
