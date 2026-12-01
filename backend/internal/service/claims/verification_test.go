package claims

import (
	"testing"

	"plumb.app/backend/internal/engines/ledgerview"
)

// A claim that has not been checked yet takes no seal from a document-wide verification (b2-09): "verified <commit>"
// next to "not checked yet" would contradict itself.
func TestVerificationOfOwnOnly(t *testing.T) {
	rows := []ledgerview.Verification{
		{DocID: "d", VerifiedCommitOID: "docwide", At: 5},
		{DocID: "d", ClaimKey: "other", VerifiedCommitOID: "other-claim", At: 9},
	}
	if v := verificationOf(rows, "d", "k", false); v == nil || v.Commit != "docwide" {
		t.Fatalf("a checked claim falls back to the document-wide verification, got %+v", v)
	}
	if v := verificationOf(rows, "d", "k", true); v != nil {
		t.Fatalf("a not-checked-yet claim must show no document-wide seal, got %+v", v)
	}
	rows = append(rows, ledgerview.Verification{DocID: "d", ClaimKey: "k", VerifiedCommitOID: "own", At: 7})
	if v := verificationOf(rows, "d", "k", true); v == nil || v.Commit != "own" {
		t.Fatalf("its own verification still counts, got %+v", v)
	}
}
