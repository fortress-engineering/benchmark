package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestSupplyLostRepliesAndFinalRelease(t *testing.T) {
	var office, merchant, warehouse []byte
	bank := func(_ string, _ wire.Command) wire.Result { return wire.Result{Code: "ok"} }
	peer := func(service string, c wire.Command) wire.Result {
		t.Helper()
		var reply wire.Result
		switch service {
		case "merchant":
			merchant, reply = Merchant(merchant, c, bank)
		case "warehouse":
			warehouse, reply = Warehouse(warehouse, c, nil)
		default:
			t.Fatal(service)
		}
		return reply
	}
	lose := false
	call := func(service string, c wire.Command) wire.Result {
		result := peer(service, c)
		if lose {
			lose = false
			if result.Code != "ok" {
				t.Fatalf("unexpected peer failure %v", result)
			}
			return wire.Result{Code: "lost"}
		}
		return result
	}
	step := func(c wire.Command, code string) {
		t.Helper()
		next, r := Supply(office, c, call)
		if r.Code != code || r.Rows != nil || (code != "ok" && !bytes.Equal(next, office)) {
			t.Fatalf("%+v: %v, expected %s and atomic update", c, r, code)
		}
		office = next
	}
	ok := func(c wire.Command) { t.Helper(); step(c, "ok") }
	view := func(op, id, want string) {
		t.Helper()
		next, r := Supply(office, wire.Command{Op: op, ID: id}, nil)
		if !bytes.Equal(next, office) || r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != want {
			t.Fatalf("%s %s: %v want %s", op, id, r, want)
		}
	}
	peer("warehouse", wire.Command{Op: "site", ID: "s", Units: 10})
	peer("merchant", wire.Command{Op: "fund", ID: "f", Amount: 5})
	ok(wire.Command{Op: "supplier", ID: "v", Amount: 5, Day: 2, Kind: "import"})
	ok(wire.Command{Op: "terms", ID: "a", Ref: "v", SKU: "k", Amount: 1, Units: 1, Tax: 5000, Day: 3})
	ok(wire.Command{Op: "plan", ID: "p", Site: "s", SKU: "k", Amount: 10})
	ok(wire.Command{Op: "survey", ID: "p"})
	for _, id := range []string{"t", "u"} {
		ok(wire.Command{Op: "solicit", ID: id, Ref: "p", Units: 3, Day: 2, Actor: "sol"})
		ok(wire.Command{Op: "bid", ID: id, Ref: id, Key: "a", Amount: 1, Day: 3})
	}
	view("rank", "t", "t:v:5:2:3")
	ok(wire.Command{Op: "advance", Day: 3})
	ok(wire.Command{Op: "award", ID: "o", Ref: "t", Actor: "buyer"})
	step(wire.Command{Op: "rank", ID: "u"}, "empty")
	step(wire.Command{Op: "revise", ID: "v", Amount: 4, Day: 1}, "exposure")
	ok(wire.Command{Op: "revise", ID: "v", Amount: 10, Day: 1})
	view("rank", "u", "u:v:5:2:3")
	ok(wire.Command{Op: "advance", Day: 4})
	step(wire.Command{Op: "award", ID: "new", Ref: "u", Actor: "buyer"}, "empty")
	ok(wire.Command{Op: "slot", ID: "w", Site: "s", Day: 4, Units: 3})
	for n, id := range []string{"x", "y"} {
		ok(wire.Command{Op: "book", ID: id, Ref: "o", Key: "w", Units: n + 1})
		ok(wire.Command{Op: "arrive", ID: id, Actor: "clerk"})
		ok(wire.Command{Op: "accept", ID: id, Actor: "checker"})
		put := wire.Command{Op: "putaway", ID: id}
		lose = true
		step(put, "deferred")
		ok(put)
		ok(put)
		ok(wire.Command{Op: "invoice", ID: id, Ref: id, Amount: 999, Actor: "submit"})
		view("bill", id, id+":999:0:6:disputed:submit:-:-:0")
		ok(wire.Command{Op: "resolve", ID: id, Amount: 1 + 3*n, Tax: 2 * n, Actor: "resolver"})
		step(wire.Command{Op: "approve", ID: id, Actor: "clerk"}, "forbidden")
		ok(wire.Command{Op: "approve", ID: id, Actor: "accountant"})
		remit := wire.Command{Op: "remit", ID: id}
		lose = true
		step(remit, "deferred")
		ok(remit)
		clear := wire.Command{Op: "clear", ID: id}
		step(clear, "waiting")
		peer("merchant", wire.Command{Op: "authorize", ID: "P:" + id, Actor: "director"})
		peer("merchant", wire.Command{Op: "send", ID: "P:" + id})
		ok(clear)
		ok(clear)
		if n == 0 {
			view("partner", "v", "import:active:10:1:5:0")
		}
	}
	view("partner", "v", "import:active:10:1:0:0")
	view("purchase", "o", "v:t:3:5:2:3:complete:3:3:3:3")
	view("quality", "v", "3:3:3:0")
}
