package border_test

import (
	"testing"

	"network/group/border"
	"network/wire"
)

func draft(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, handle: border.Customs}
	h.exchange(command{Op: "importer", ID: "I", Ref: "U", Actor: "B"}, "charter", command{Op: "unit", ID: "U"},
		wire.Result{Code: "ok", Rows: map[string]string{"U": "F:S:50:active"}}, "ok")
	h.read(command{Op: "identity", ID: "I"}, "U:F:B:licensed")
	h.check(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{}}, nil)
	h.write(command{Op: "tariff", ID: "T", SKU: "X", Kind: "US", Amount: 5000, Tax: 5000, Day: 1},
		command{Op: "bond", ID: "G", Ref: "I", Amount: 7, Day: 1},
		command{Op: "manifest", ID: "D", Ref: "I", Site: "S", Kind: "US", Actor: "B"},
		command{Op: "goods", ID: "A", Ref: "D", SKU: "X", Units: 10, Amount: 5})
	return h
}

func TestFilingIsAtomicAndFollowsEffectiveDates(t *testing.T) {
	h := draft(t)
	file := command{Op: "file", ID: "D", Key: "G"}
	h.write(command{Op: "goods", ID: "Z", Ref: "D", SKU: "Y", Units: 1, Amount: 1})
	h.reject(file, "missing")
	h.read(command{Op: "item", ID: "A"}, "D:X:10:5:listed:-:0:0:0:0")
	h.write(command{Op: "tariff", ID: "Y", SKU: "Y", Kind: "US", Amount: 10000, Day: 1})
	h.reject(file, "limit")
	h.read(command{Op: "coverage", ID: "G"}, "I:7:1:0")
	h.write(command{Op: "remove", ID: "Z"}, command{Op: "ban", ID: "US"})
	h.reject(file, "embargo")
	h.write(command{Op: "lift", ID: "US"}, file, command{Op: "tariff", ID: "T2", SKU: "X", Kind: "US", Day: 2}, command{Op: "advance", Day: 2})
	h.read(command{Op: "quote", ID: "Q", SKU: "X", Kind: "US", Amount: 5}, "T2:0:0:0")
	h.read(command{Op: "coverage", ID: "G"}, "I:7:1:7")
	h.write(command{Op: "withdraw", ID: "D"})
	h.read(command{Op: "item", ID: "A", Version: 1}, "D:X:10:5:cancelled:T:3:4")
	h.read(command{Op: "item", ID: "Z", Version: 1}, "D:Y:1:1:removed:-:0:0")
	h.read(command{Op: "coverage", ID: "G"}, "I:7:1:0")
	h.check(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{}}, nil)
}

func released(t *testing.T) *history {
	t.Helper()
	h := draft(t)
	h.write(command{Op: "file", ID: "D", Key: "G"}, command{Op: "suspend", ID: "I"},
		command{Op: "inspect", ID: "D", Actor: "A", Kind: "hold", Amount: 10},
		command{Op: "appeal", ID: "D", Actor: "B"}, command{Op: "decide", ID: "D", Actor: "C", Amount: 3})
	auth := command{Op: "authorize", ID: "D", Key: "M", Actor: "C"}
	h.reject(auth, "balance")
	pay := command{Op: "remit", ID: "P", Ref: "D", Key: "W", Amount: 10, Actor: "K"}
	h.exchange(pay, "treasury", command{Op: "wire", ID: "W"}, wire.Result{Code: "ok", Rows: map[string]string{"W": "F:1:0:3:K:M:A:posted"}}, "waiting")
	h.exchange(pay, "treasury", command{Op: "wire", ID: "W"}, wire.Result{Code: "ok", Rows: map[string]string{"W": "F:10:0:3:K:M:A:final"}}, "ok")
	h.read(command{Op: "payment", ID: "P"}, "D:W:10:K")
	h.retry(auth, "charter", command{Op: "sign", ID: "D", Ref: "M", Site: "U", Actor: "C", Key: "customs", Kind: "inspect", Amount: 1}, "ok")
	h.read(command{Op: "coverage", ID: "G"}, "I:7:1:0")
	h.write(command{Op: "permit", ID: "L", Ref: "A", Units: 8}, command{Op: "consign", ID: "L"})
	h.reject(command{Op: "permit", ID: "N", Ref: "A", Units: 3}, "shortage")
	h.retry(command{Op: "unload", ID: "L"}, "warehouse", command{Op: "receive", ID: "B~L", Site: "S", SKU: "X", Units: 8}, "duplicate")
	return h
}

func TestPartialReleaseAndClosure(t *testing.T) {
	h := released(t)
	h.reject(command{Op: "finish", ID: "D"}, "incomplete")
	h.read(command{Op: "item", ID: "A"}, "D:X:10:5:free:T:3:4:8:0")
	h.write(command{Op: "permit", ID: "N", Ref: "A", Units: 2}, command{Op: "retract", ID: "N"},
		command{Op: "permit", ID: "O", Ref: "A", Units: 2}, command{Op: "consign", ID: "O"})
	h.exchange(command{Op: "unload", ID: "O"}, "warehouse", command{Op: "receive", ID: "B~O", Site: "S", SKU: "X", Units: 2}, wire.Result{Code: "ok"}, "ok")
	h.write(command{Op: "finish", ID: "D"})
	h.read(command{Op: "declaration", ID: "D"}, "I:S:US:closed:G:3:4:10:3")
	h.check(command{Op: "summary", ID: "I"}, wire.Result{Code: "ok", Rows: map[string]string{"S": "3:4:3:10:0:10"}}, nil)
}
