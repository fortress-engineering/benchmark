package energy

import (
	"network/wire"
	"testing"
)

func TestProcurement(t *testing.T) {
	h := history{T: t, handle: Grid}
	// Every operation starts without a route. A peer call outside the
	// designated request (or more than one per request) fails immediately.
	expect := func(service string, request cmd, code, value string) {
		t.Helper()
		if h.call != nil {
			t.Fatal("previous route unused")
		}
		h.call = func(to string, c cmd) wire.Result {
			if to != service || c != request {
				t.Fatalf("unexpected peer call %s %#v", to, c)
			}
			h.call = nil
			result := wire.Result{Code: code}
			if value != "" {
				result.Rows = rows{c.ID: value}
			}
			return result
		}
	}
	h.check(cmd{Op: "invite", ID: "R", Day: 0, Site: "U", Actor: "B", Units: 7, Amount: 20}, "invalid", nil)
	expect("charter", cmd{Op: "unit", ID: "U"}, "ok", "C:S:100:active")
	h.ok(cmd{Op: "invite", ID: "R", Day: 1, Site: "U", Actor: "B", Units: 7, Amount: 20})
	h.read("round", "R", "U:1:B:7:20:bidding:-:0")
	h.check(cmd{Op: "bid", ID: "d", Ref: "R", Actor: "B"}, "separation", nil)
	h.ok(cmd{Op: "bid", ID: "d", Ref: "R", Actor: "D", Units: 2, Amount: 2})
	h.check(cmd{Op: "bid", ID: "e", Ref: "R", Actor: "D"}, "duplicate", nil)
	h.check(cmd{Op: "clear", ID: "R", Actor: "D"}, "separation", nil)
	h.check(cmd{Op: "clear", ID: "R", Actor: "J"}, "short", nil)
	h.ok(cmd{Op: "bid", ID: "early", Ref: "R", Actor: "J", Units: 9, Amount: 1})
	h.ok(cmd{Op: "withdraw", ID: "early", Actor: "J"})
	// At the marginal level the quotas are 1.25, 1.25, 2.5. The
	// largest remainder belongs to z despite its lexicographic rank.
	h.ok(cmd{Op: "bid", ID: "a", Ref: "R", Actor: "A", Units: 2, Amount: 10})
	h.ok(cmd{Op: "bid", ID: "b", Ref: "R", Actor: "Q", Units: 2, Amount: 10})
	h.ok(cmd{Op: "bid", ID: "z", Ref: "R", Actor: "Z", Units: 4, Amount: 10})
	h.ok(cmd{Op: "bid", ID: "h", Ref: "R", Actor: "H", Units: 2, Amount: 11})
	h.ok(cmd{Op: "clear", ID: "R", Actor: "J"})
	h.check(cmd{Op: "book", ID: "R"}, "ok", rows{"a": "A:2:10:1", "b": "Q:2:10:1", "z": "Z:4:10:3", "d": "D:2:2:2", "h": "H:2:11:0"})
	h.read("award", "h", "R:H:2:11:rejected:0")
	h.check(cmd{Op: "confirm", ID: "R", Actor: "J", Ref: "M"}, "separation", nil)
	sign := cmd{Op: "sign", ID: "R", Actor: "K", Ref: "M", Site: "U", Key: "grid", Kind: "procure", Amount: 7}
	confirm := cmd{Op: "confirm", ID: "R", Actor: "K", Ref: "M"}
	for _, code := range []string{"lost", "offline", "expired", "ok"} {
		expect("charter", sign, code, "")
		if code == "offline" || code == "lost" {
			code = "deferred"
		}
		h.check(confirm, code, nil)
	}
	h.check(cmd{Op: "reconcile", ID: "R", Actor: "K"}, "denied", nil)
	h.check(cmd{Op: "reconcile", ID: "R", Actor: "J"}, "invalid", nil)
	h.check(cmd{Op: "reconcile", ID: "R", Actor: "J", Amount: 11}, "empty", nil)
	attach := func(id, period, projection, code string) {
		t.Helper()
		expect("metering", cmd{Op: "consumption", ID: period}, "ok", projection)
		h.check(cmd{Op: "allocate", ID: id, Ref: "R", Key: period}, code, nil)
	}
	attach("L", "P", "U:F:1:4:3:25:1:1", "ok")
	h.check(cmd{Op: "allocate", ID: "L2", Ref: "R", Key: "P"}, "duplicate", nil)
	attach("L2", "P2", "U:F:1:5:8:1:4:0", "mismatch")
	attach("L2", "P2", "U:F:1:4:8:1:4:0", "duplicate")
	h.ok(cmd{Op: "remove", ID: "L"})
	attach("L2", "P", "U:F:1:4:3:25:1:1", "ok")
	attach("L3", "Q", "U:G:1:4:8:1:4:0", "ok")
	h.ok(cmd{Op: "reconcile", ID: "R", Actor: "J", Amount: 11, Tax: 8})
	h.read("balance", "R", "-15:7:0:22:-106:1")
	h.read("line", "L2", "R:P:F:4:3:25:1:settled")
	h.check(cmd{Op: "invoice", ID: "I", Ref: "d", Actor: "D", Amount: 20}, "conflict", nil)
	h.check(cmd{Op: "countersign", ID: "R", Actor: "B"}, "separation", nil)
	h.ok(cmd{Op: "countersign", ID: "R", Actor: "K"})
	h.check(cmd{Op: "close", ID: "R"}, "incomplete", nil)
	h.check(cmd{Op: "invoice", ID: "I", Ref: "d", Actor: "D", Amount: 4}, "mismatch", nil)
	h.ok(cmd{Op: "invoice", ID: "I", Ref: "d", Actor: "D", Amount: 20})
	h.ok(cmd{Op: "reject", ID: "I", Actor: "B"})
	h.ok(cmd{Op: "invoice", ID: "N", Ref: "d", Actor: "D", Amount: 20})
	for _, actor := range []string{"J", "B", "D"} {
		h.check(cmd{Op: "approve", ID: "N", Actor: actor}, "separation", nil)
	}
	h.ok(cmd{Op: "approve", ID: "N", Actor: "K"})
	transfer := func(id, ref, value, code string) {
		t.Helper()
		expect("treasury", cmd{Op: "wire", ID: ref}, "ok", "F:"+value)
		h.check(cmd{Op: "settle", ID: id, Ref: ref}, code, nil)
	}
	transfer("N", "W", "21:0:1:M:R:A:pending", "waiting")
	transfer("N", "W", "21:0:1:M:R:A:final", "excess")
	transfer("N", "W", "6:0:1:M:R:A:final", "ok")
	h.read("payable", "N", "d:20:partial:6")
	transfer("N", "X", "14:0:1:M:R:A:final", "ok")
	h.check(cmd{Op: "evidence", ID: "N"}, "ok", rows{"W": "6", "X": "14"})
	for id, actor := range map[string]string{"a": "A", "b": "Q", "z": "Z"} {
		amount, n := 10, "10"
		if id == "z" {
			amount, n = 30, "30"
		}
		h.ok(cmd{Op: "invoice", ID: id, Ref: id, Actor: actor, Amount: amount})
		h.ok(cmd{Op: "approve", ID: id, Actor: "K"})
		h.check(cmd{Op: "settle", ID: id, Ref: "W"}, "duplicate", nil)
		transfer(id, id, n+":0:1:M:R:A:final", "ok")
	}
	h.ok(cmd{Op: "close", ID: "R"})
	h.check(cmd{Op: "report", ID: "R"}, "ok", rows{"D": "2:20", "A": "1:10", "Q": "1:10", "Z": "3:30"})
	if h.call != nil {
		t.Fatal("unused route")
	}
}

func TestTiesAndLargeShortfall(t *testing.T) {
	h := history{T: t, handle: Grid, call: func(service string, c cmd) wire.Result {
		switch c.Op {
		case "unit":
			return wire.Result{Code: "ok", Rows: rows{c.ID: "C:S:100:active"}}
		case "sign":
			return wire.Result{Code: "ok"}
		case "consumption":
			return wire.Result{Code: "ok", Rows: rows{c.ID: "U:F:1:96:96000000:0:1000000:0"}}
		default:
			panic(service)
		}
	}}
	h.ok(cmd{Op: "invite", ID: "R", Day: 1, Site: "U", Actor: "B", Units: 1, Amount: 10})
	for _, id := range []string{"a", "Z", "b"} {
		h.ok(cmd{Op: "bid", ID: id, Ref: "R", Actor: id, Units: 1000000, Amount: 10})
	}
	h.ok(cmd{Op: "clear", ID: "R", Actor: "J"})
	h.read("award", "Z", "R:Z:1000000:10:awarded:1")
	h.read("award", "a", "R:a:1000000:10:rejected:0")
	h.ok(cmd{Op: "invite", ID: "L", Day: 1, Site: "U", Actor: "B", Units: 1000000, Amount: 1000000})
	h.ok(cmd{Op: "bid", ID: "X", Ref: "L", Actor: "A", Units: 1000000, Amount: 1000000})
	h.ok(cmd{Op: "clear", ID: "L", Actor: "J"})
	h.ok(cmd{Op: "confirm", ID: "L", Actor: "K", Ref: "M"})
	h.ok(cmd{Op: "allocate", ID: "I", Ref: "L", Key: "P"})
	h.ok(cmd{Op: "reconcile", ID: "L", Actor: "J", Amount: 1000000})
	h.read("balance", "L", "96000000:1000000:95000000:0:96000000000000:0")
	h.ok(cmd{Op: "invoice", ID: "N", Ref: "X", Amount: 1000000000000, Actor: "A"})
}

func TestCorruptStoreRejected(t *testing.T) {
	data, _ := Metering(nil, cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 5}, facility)
	data[len(data)-4] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted corrupt storage")
		}
	}()
	Metering(data, cmd{Op: "instrument", ID: "M"}, nil)
}
