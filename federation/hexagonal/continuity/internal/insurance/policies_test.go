package insurance_test

import (
	"network/group/continuity/internal/insurance"
	"testing"
)

// Substitute an independently committing signer directly at the business port.
// The first acceptance consumes capacity even when the caller sees no reply.
type signatures map[string]insurance.Signature

func (s signatures) Sign(request insurance.Signature) string {
	previous, exists := s[request.Request]
	if !exists {
		s[request.Request] = request
		return "deferred"
	}
	if request != previous {
		return "disputed"
	}
	return ""
}

func TestRetryAgainstCommittedSignature(t *testing.T) {
	b := insurance.New()
	b.Policies["policy"] = &insurance.Policy{Unit: "branch", Underwriter: "seller", Status: "quoted", Limit: 100, Share: 10000}
	signer := signatures{}
	if code := b.Bind("policy", "buyer", "first", 30, signer); code != "deferred" {
		t.Fatal(code)
	}
	if code := b.Bind("policy", "buyer", "second", 30, signer); code != "disputed" {
		t.Fatal(code)
	}
	if len(signer) != 1 || b.Policies["policy"].Status != "quoted" {
		t.Fatal("independent commits not preserved")
	}
	if code := b.Bind("policy", "buyer", "first", 30, signer); code != "" {
		t.Fatal(code)
	}
	if len(signer) != 1 || b.Policies["policy"].Status != "bound" {
		t.Fatal("retry did not reconcile the existing signature")
	}
}
