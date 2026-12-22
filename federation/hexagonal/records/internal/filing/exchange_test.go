package filing_test

import (
	"testing"

	"network/group/records/internal/filing"
)

// The peer can reach its final decision before delivery is acknowledged.
type refusingBureau struct {
	t        *testing.T
	attempts int
}

func (b *refusingBureau) Receive(id, sender string, serial, protocol int, body string) string {
	b.t.Helper()
	if id != "child" || sender != "s" || serial != 2 || protocol != 2 || body != "2,s,2,5,first,1;credit,a,8,2,k" {
		b.t.Fatalf("unexpected receipt %s %s %d %d %q", id, sender, serial, protocol, body)
	}
	b.attempts++
	if b.attempts == 1 {
		return "deferred"
	}
	return ""
}

func (b *refusingBureau) Status(id string) (string, string, string) {
	if id != "child" || b.attempts != 2 {
		b.t.Fatal("wrong receipt identity")
	}
	return "rejected", "revision", ""
}

func TestRejectedReplacementKeepsEffectiveParentAndReservedSerial(t *testing.T) {
	b := filing.New()
	b.Senders["s"] = &filing.Sender{Protocol: 2, LastSerial: 1, Officer: "officer", Status: "enabled"}
	b.Returns["first"] = &filing.Return{Sender: "s", Status: "accepted", Period: 5, Protocol: 1, Serial: 1}
	b.Returns["child"] = &filing.Return{Sender: "s", Status: "draft", Period: 5, Parent: "first", Protocol: 2}
	b.Items["k"] = &filing.Item{Return: "child", Kind: "credit", Key: "a", A: 8, B: 2, Status: "included"}
	if failure := b.Submit("child"); failure != "" {
		t.Fatal(failure)
	}
	b.Returns["child"].Status = "signed"
	bureau := &refusingBureau{t: t}
	if failure := b.Send("child", bureau); failure != "deferred" || b.Returns["child"].Status != "signed" {
		t.Fatalf("first attempt %q", failure)
	}
	if failure := b.Send("child", bureau); failure != "" {
		t.Fatal(failure)
	}
	if failure := b.Poll("child", bureau); failure != "" {
		t.Fatal(failure)
	}
	if id, _ := b.Effective("s", 5); id != "first" {
		t.Fatal(id)
	}
	if failure := b.Amend("next", "first", "p"); failure != "duplicate" {
		t.Fatalf("amend before void %q", failure)
	}
	if failure := b.Void("child"); failure != "" {
		t.Fatal(failure)
	}
	if b.Returns["child"].Reason != "revision" || b.Chain("child")["child"] != nil {
		t.Fatal("incorrect void history")
	}
	if failure := b.Amend("next", "first", "p"); failure != "" {
		t.Fatal(failure)
	}
	b.Items["new"] = &filing.Item{Return: "next", Kind: "credit", Key: "a", A: 9, B: 1, Status: "included"}
	if failure := b.Submit("next"); failure != "" {
		t.Fatal(failure)
	}
	if b.Returns["next"].Serial != 3 {
		t.Fatal("serial reused")
	}
}
