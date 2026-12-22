package wire

import "testing"

func TestCustody(t *testing.T) {
	for _, r := range []struct{ service, op, id, writer string }{
		{"warehouse", "dock", "id", "merchant"},
		{"bank", "send", "id", "merchant"},
		{"carrier", "book", "id", "merchant"},
		{"carrier", "book", "S~id", "sales"},
		{"warehouse", "adjust", "sheet", "count"},
		{"merchant", "refund", "P:bill", "supply"},
		{"warehouse", "receive", "W~id", "fleet"},
		{"warehouse", "dispatch", "L~unit", "rental"},
		{"merchant", "fund", "U~id", "subscription"},
		{"warehouse", "reserve", "Q~hold", "assurance"},
		{"merchant", "order", "S~sale", "sales"},
		{"carrier", "book", "R~id", "service"},
		{"warehouse", "cancel", "M~id", "plant"},
	} {
		e := envelope{Service: r.service, Command: Command{Op: r.op, ID: r.id}}
		if !forbidden(e, "") || !forbidden(e, "unrelated") || forbidden(e, r.writer) {
			t.Fatal(r)
		}
	}
}

func TestLockOrder(t *testing.T) {
	services := []string{"scheduler", "assurance", "rental", "ledger", "subscription", "supply", "service", "sales", "plant", "fleet", "count", "merchant", "bank", "warehouse", "carrier"}
	for i, s := range services {
		for _, blocked := range services[:i+1] {
			if allowed(s, blocked) {
				t.Fatalf("inversion %s => %s", s, blocked)
			}
		}
	}
}

func TestNonMerchantCannotDock(t *testing.T) {
	e := envelope{Service: "warehouse", Command: Command{Op: "dock", ID: "R"}}
	for _, caller := range []string{"sales", "plant", "count", "supply", "service", "assurance", "rental", "fleet"} {
		if !allowed(caller, "warehouse") || !forbidden(e, caller) {
			t.Fatal(caller)
		}
	}
}
