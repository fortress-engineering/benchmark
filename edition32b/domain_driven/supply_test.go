package main

import (
	"bytes"
	"network/wire"
	"testing"
)

// Exercise independent snapshots, including a lost response after each
// authority has already committed its reserved P: instruction.
func TestSupplySettlement(t *testing.T) {
	type cmd = wire.Command
	var state, w, m []byte
	lose := false
	bank := func(service string, c cmd) wire.Result {
		if service != "bank" || c.Op != "send" {
			t.Fatal(service, c)
		}
		return wire.Result{Code: "ok"}
	}
	peer := func(service string, c cmd) wire.Result {
		var r wire.Result
		switch service {
		case "warehouse":
			w, r = warehouse(w, c, nil)
		case "merchant":
			m, r = merchant(m, c, bank)
		default:
			t.Fatal(service)
		}
		if lose {
			if r.Code != "ok" {
				t.Fatal("expected peer commit", c, r)
			}
			lose = false
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c cmd, want string) {
		t.Helper()
		next, r := supply(state, c, peer)
		if r.Code != want || r.Rows != nil || want != "ok" && !bytes.Equal(state, next) {
			t.Fatalf("%+v got %+v want %s", c, r, want)
		}
		state = next
	}
	ok := func(c cmd) { t.Helper(); run(c, "ok") }
	check := func(op, id, want string) {
		t.Helper()
		next, r := supply(state, cmd{Op: op, ID: id}, nil)
		if !bytes.Equal(state, next) || r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != want {
			t.Fatalf("%s %s got %+v want %s", op, id, r, want)
		}
	}
	peer("warehouse", cmd{Op: "site", ID: "S", Units: 10})
	ok(cmd{Op: "supplier", ID: "V", Kind: "import", Amount: 5, Day: 1})
	ok(cmd{Op: "terms", ID: "F", Ref: "V", SKU: "K", Units: 1, Amount: 1, Tax: 5000, Day: 3})
	ok(cmd{Op: "plan", ID: "P", Site: "S", SKU: "K", Amount: 6})
	ok(cmd{Op: "survey", ID: "P"})
	for _, id := range []string{"T", "U"} {
		ok(cmd{Op: "solicit", ID: id, Ref: "P", Actor: "A", Day: 2, Units: 3})
		ok(cmd{Op: "bid", ID: id, Ref: id, Key: "F", Amount: 1, Day: 3})
		check("rank", id, id+":V:5:2:3")
	}
	ok(cmd{Op: "advance", Day: 3})
	ok(cmd{Op: "award", ID: "O", Ref: "T", Actor: "B"})
	run(cmd{Op: "rank", ID: "U"}, "empty")
	run(cmd{Op: "revise", ID: "V", Amount: 4, Day: 5}, "exposure")
	ok(cmd{Op: "revise", ID: "V", Amount: 10, Day: 5})
	check("rank", "U", "U:V:5:2:3")
	ok(cmd{Op: "slot", ID: "W", Site: "S", Units: 3, Day: 4})
	ok(cmd{Op: "book", ID: "L", Ref: "O", Key: "W", Units: 1})
	ok(cmd{Op: "book", ID: "M", Ref: "O", Key: "W", Units: 2})
	check("inbound", "L", "O:W:1:1:0:scheduled:0:0:-:-")
	check("inbound", "M", "O:W:2:4:2:scheduled:0:0:-:-")
	ok(cmd{Op: "advance", Day: 4})
	run(cmd{Op: "rank", ID: "U"}, "empty")
	check("agreement", "F", "V:K:1:1:5000:3:active")
	ok(cmd{Op: "suspend", ID: "V"})
	for _, id := range []string{"M", "L"} {
		ok(cmd{Op: "arrive", ID: id, Actor: "C"})
		run(cmd{Op: "accept", ID: id, Actor: "C"}, "forbidden")
		ok(cmd{Op: "accept", ID: id, Actor: "D"})
		lose = true
		run(cmd{Op: "putaway", ID: id}, "deferred")
		ok(cmd{Op: "putaway", ID: id})
		ok(cmd{Op: "putaway", ID: id})
		ok(cmd{Op: "invoice", ID: id, Ref: id, Actor: "E", Amount: 1})
	}
	check("quality", "V", "3:3:3:0")
	check("aging", "V", "5:0:0:0:4")
	ok(cmd{Op: "advance", Day: 36})
	check("aging", "V", "0:0:5:0:4")
	ok(cmd{Op: "resolve", ID: "M", Actor: "F", Amount: 4, Tax: 2})
	run(cmd{Op: "approve", ID: "M", Actor: "F"}, "forbidden")
	peer("merchant", cmd{Op: "fund", ID: "money", Amount: 5})
	for _, id := range []string{"L", "M"} {
		check("partner", "V", "import:suspended:10:5:5:"+map[string]string{"L": "5", "M": "4"}[id])
		ok(cmd{Op: "approve", ID: id, Actor: "G"})
		lose = true
		run(cmd{Op: "remit", ID: id}, "deferred")
		ok(cmd{Op: "remit", ID: id})
		run(cmd{Op: "clear", ID: id}, "waiting")
		peer("merchant", cmd{Op: "authorize", ID: "P:" + id, Actor: "H"})
		peer("merchant", cmd{Op: "send", ID: "P:" + id})
		ok(cmd{Op: "clear", ID: id})
		ok(cmd{Op: "clear", ID: id})
	}
	check("bill", "M", "M:1:0:5:paid:E:F:G:36")
	check("purchase", "O", "V:T:3:5:2:3:complete:3:3:3:3")
	check("partner", "V", "import:suspended:10:5:0:0")
}
