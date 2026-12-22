package adapter

import (
	"network/wire"
	"testing"
)

func approvedSheet(t *testing.T) (*commandSession, *commandSession) {
	w := &commandSession{t: t, handler: Warehouse}
	w.apply(wire.Command{Op: "site", ID: "S", Units: 11},
		wire.Command{Op: "receive", ID: "A", Site: "S", SKU: "part", Units: 10},
		wire.Command{Op: "reserve", ID: "A", Site: "S", SKU: "part", Units: 3},
		wire.Command{Op: "dock", ID: "A", Ref: "R", Site: "S", SKU: "part", Units: 1})
	o := &commandSession{t: t, handler: Count}
	o.apply(wire.Command{Op: "policy", ID: "p", SKU: "part", Amount: 100000, Units: 2, Tax: 1999, Day: 10},
		wire.Command{Op: "register", ID: "line", Ref: "p", Site: "S"})
	o.peer = func(service string, c wire.Command) wire.Result {
		if service != "warehouse" {
			t.Fatal(service)
		}
		var r wire.Result
		w.state, r = Warehouse(w.state, c, nil)
		return r
	}
	o.apply(wire.Command{Op: "open", ID: "A", Ref: "line", Actor: "P"},
		wire.Command{Op: "zone", ID: "b", Ref: "A", Key: "one"},
		wire.Command{Op: "observe", ID: "b", Actor: "X", Units: 9})
	o.step(wire.Command{Op: "check", ID: "b", Actor: "X", Units: 9}, "forbidden")
	o.apply(wire.Command{Op: "check", ID: "b", Actor: "Y", Units: 7})
	o.expect("exposure", "A", "1:1:1:0:0")
	o.step(wire.Command{Op: "resolve", ID: "b", Actor: "P", Units: 8}, "forbidden")
	o.apply(wire.Command{Op: "resolve", ID: "b", Actor: "Z", Units: 8},
		wire.Command{Op: "submit", ID: "A", Actor: "P"})
	o.expect("tally", "b", "A:one:resolved:9:7:8:X:Y:Z")
	o.expect("sheet", "A", "line:P:1:10:3:exceptional:8:-2:-200000:-:-:-:0")
	o.step(wire.Command{Op: "investigate", ID: "A", Kind: "loss", Actor: "Y"}, "forbidden")
	o.apply(wire.Command{Op: "investigate", ID: "A", Kind: "loss", Actor: "analyst"})
	for _, actor := range []string{"X", "Y", "Z", "P", "analyst"} {
		o.step(wire.Command{Op: "approve", ID: "A", Actor: actor}, "forbidden")
	}
	o.apply(wire.Command{Op: "approve", ID: "A", Actor: "boss"})
	return o, w
}

func TestCountReservationChangedBeforePost(t *testing.T) {
	o, w := approvedSheet(t)
	w.apply(wire.Command{Op: "reserve", ID: "B", Site: "S", SKU: "part", Units: 1})
	o.apply(wire.Command{Op: "post", ID: "A"}, wire.Command{Op: "seal", ID: "audit", Site: "S"})
	o.expect("sheet", "A", "line:P:1:10:3:obsolete:8:-2:-200000:loss:analyst:boss:0")
	w.step(wire.Command{Op: "adjustment", ID: "A"}, "missing")
	stock := w.step(wire.Command{Op: "stock", Site: "S", SKU: "part"}, "ok")
	if stock["part"] != "10:4:1:0:0:open" {
		t.Fatal(stock)
	}
	o.expect("classify", "line", "S:part:1:A:0:0:0:0")
	o.apply(wire.Command{Op: "abandon", ID: "A", Actor: "P"})
	o.expect("report", "audit", "S:1:0:1:0:0:0:0:0:0")
	o.expect("classify", "line", "S:part:1:-:0:0:0:0")
}

func TestCountPostLostAfterWarehouseCommit(t *testing.T) {
	o, w := approvedSheet(t)
	post := wire.Command{Op: "post", ID: "A"}
	peer := o.peer
	o.peer = func(service string, c wire.Command) wire.Result {
		if r := peer(service, c); r.Code != "ok" {
			t.Fatal(r)
		}
		return wire.Result{Code: "lost"}
	}
	o.step(post, "deferred")
	o.step(wire.Command{Op: "abandon", ID: "A", Actor: "P"}, "conflict")
	w.expect("adjustment", "A", "S:part:10:3:8:boss")
	w.apply(wire.Command{Op: "restrict", ID: "S", Kind: "frozen"})
	o.peer = peer
	o.apply(wire.Command{Op: "advance", Day: 4}, post)
	o.peer = nil
	o.apply(post, wire.Command{Op: "seal", ID: "audit", Site: "S"})
	o.expect("classify", "line", "S:part:14:-:1:0:2:0")
	o.expect("report", "audit", "S:4:1:0:0:0:-200000:200000:200000:0")
	stock := w.step(wire.Command{Op: "stock", Site: "S", SKU: "part"}, "ok")
	if stock["part"] != "8:3:1:0:2:frozen" {
		t.Fatal(stock)
	}
}
