package field_test

import (
	"network/group/continuity/internal/field"
	"testing"
)

type roster map[string]field.Credential

func (r roster) Credential(key string) (field.Credential, string) {
	c, ok := r[key]
	if !ok {
		return field.Credential{}, "missing"
	}
	return c, ""
}

func TestDispatchRechecksCredential(t *testing.T) {
	n := field.New()
	n.Facilities["f"] = &field.Facility{Kind: "data", Status: "operating", Custodian: "lead"}
	if code := n.Report("i", "f", "fire", "member"); code != "" {
		t.Fatal(code)
	}
	if code := n.Triage("i", "lead", 24); code != "" {
		t.Fatal(code)
	}
	r := roster{}
	for _, step := range []struct {
		credential field.Credential
		want       string
	}{
		{field.Credential{Worker: "other", Activity: "data"}, "mismatch"},
		{field.Credential{Worker: "tech", Activity: "data", Through: 2}, "conflict"},
		{field.Credential{Worker: "tech", Activity: "data", Through: 2, Current: true}, ""},
	} {
		r["key"] = step.credential
		if code := n.Dispatch("i", "tech", "key", r); code != step.want {
			t.Fatalf("got %q, want %q", code, step.want)
		}
	}
}
