package border_test

import (
	"network/group/border"
	"testing"
)

func manifest(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, handle: border.Customs}
	register := command{Op: "importer", ID: "A", Ref: "U", Actor: "B"}
	unit := command{Op: "unit", ID: "U"}
	h.peer(register, "charter", unit, "offline", "", "deferred")
	h.peer(register, "charter", unit, "ok", "Co:X:2:inactive", "conflict")
	h.peer(register, "charter", unit, "ok", "Co:X:2:active", "ok")
	h.read(command{Op: "identity", ID: "A"}, "U:Co:B:licensed")
	h.expect(command{Op: "summary", ID: "A"}, nil, "ok", map[string]string{})
	h.run(command{Op: "bond", ID: "S", Ref: "A", Amount: 10, Day: 3},
		command{Op: "manifest", ID: "D", Ref: "A", Kind: "IN", Site: "Z", Actor: "B"},
		command{Op: "goods", ID: "I", Ref: "D", SKU: "K", Units: 8, Amount: 5},
		command{Op: "goods", ID: "J", Ref: "D", SKU: "X", Units: 2, Amount: 2},
		command{Op: "tariff", ID: "R", SKU: "K", Kind: "IN", Amount: 1000, Tax: 2500, Day: 1})
	return h
}

func TestFilingAtomicityAndWithdrawal(t *testing.T) {
	h := manifest(t)
	file := command{Op: "file", ID: "D", Key: "S"}
	h.reject(file, "missing")
	h.read(command{Op: "item", ID: "I"}, "D:K:8:5:listed:-:0:0:0:0")
	h.run(command{Op: "remove", ID: "J"}, command{Op: "suspend", ID: "A"})
	h.reject(command{Op: "file", ID: "D", Key: "none"}, "conflict")
	h.run(command{Op: "license", ID: "A"}, command{Op: "bond", ID: "tiny", Ref: "A", Amount: 2, Day: 2})
	h.reject(command{Op: "file", ID: "D", Key: "tiny"}, "limit")
	h.read(command{Op: "coverage", ID: "tiny"}, "A:2:2:0")
	h.run(file, command{Op: "tariff", ID: "next", SKU: "K", Kind: "IN", Amount: 10000, Tax: 10000, Day: 2}, command{Op: "advance", Day: 2})
	h.read(command{Op: "quote", ID: "Q", SKU: "K", Kind: "IN", Amount: 1000000}, "next:1000000:2000000:3000000")
	h.run(command{Op: "ban", ID: "IN"})
	h.reject(command{Op: "quote", ID: "Q", SKU: "K", Kind: "IN"}, "embargo")
	h.read(command{Op: "coverage", ID: "S"}, "A:10:3:3")
	h.run(command{Op: "withdraw", ID: "D"})
	h.read(command{Op: "coverage", ID: "S"}, "A:10:3:0")
	h.read(command{Op: "declaration", ID: "D"}, "A:Z:IN:withdrawn:S:1:2:0:0")
	h.read(command{Op: "item", ID: "I", Version: 1}, "D:K:8:5:cancelled:R:1:2")
	h.read(command{Op: "item", ID: "J"}, "D:X:2:2:removed:-:0:0:0:0")
	h.expect(command{Op: "summary", ID: "A"}, nil, "ok", map[string]string{})
}

func delivered(t *testing.T) *history {
	t.Helper()
	h := manifest(t)
	h.run(command{Op: "remove", ID: "J"}, command{Op: "file", ID: "D", Key: "S"},
		command{Op: "inspect", ID: "D", Actor: "X", Kind: "hold", Amount: 9},
		command{Op: "appeal", ID: "D", Actor: "B"})
	h.reject(command{Op: "decide", ID: "D", Actor: "X", Amount: 10}, "separation")
	h.run(command{Op: "decide", ID: "D", Actor: "Y", Amount: 1})
	authorize := command{Op: "authorize", ID: "D", Key: "M", Actor: "Y"}
	h.reject(authorize, "balance")
	remit := command{Op: "remit", ID: "P", Ref: "D", Key: "W", Amount: 4, Actor: "A"}
	transfer := command{Op: "wire", ID: "W"}
	h.peer(remit, "treasury", transfer, "ok", "F:3:0:2:B:M:C:pending", "waiting")
	h.peer(remit, "treasury", transfer, "ok", "F:4:0:2:B:M:C:final", "mismatch")
	h.peer(remit, "treasury", transfer, "ok", "F:4:0:2:A:M:C:final", "ok")
	h.read(command{Op: "payment", ID: "P"}, "D:W:4:A")
	sign := command{Op: "sign", ID: "D", Ref: "M", Site: "U", Actor: "Y", Key: "customs", Kind: "inspect", Amount: 1}
	h.peer(authorize, "charter", sign, "lost", "", "deferred")
	h.read(command{Op: "coverage", ID: "S"}, "A:10:3:3")
	h.peer(authorize, "charter", sign, "ok", "", "ok")
	h.read(command{Op: "coverage", ID: "S"}, "A:10:3:0")
	h.run(command{Op: "permit", ID: "first", Ref: "I", Units: 6})
	h.reject(command{Op: "permit", ID: "extra", Ref: "I", Units: 3}, "shortage")
	h.run(command{Op: "retract", ID: "first"}, command{Op: "permit", ID: "L", Ref: "I", Units: 6}, command{Op: "consign", ID: "L"})
	unload := command{Op: "unload", ID: "L"}
	receipt := command{Op: "receive", ID: "B~L", Site: "Z", SKU: "K", Units: 6}
	h.peer(unload, "warehouse", receipt, "lost", "", "deferred")
	h.read(command{Op: "item", ID: "I"}, "D:K:8:5:free:R:1:2:0:6")
	h.peer(unload, "warehouse", receipt, "duplicate", "", "ok")
	return h
}

func TestPartialReceiptAndClosure(t *testing.T) {
	h := delivered(t)
	h.reject(command{Op: "finish", ID: "D"}, "incomplete")
	h.run(command{Op: "permit", ID: "last", Ref: "I", Units: 2}, command{Op: "consign", ID: "last"})
	h.peer(command{Op: "unload", ID: "last"}, "warehouse", command{Op: "receive", ID: "B~last", Site: "Z", SKU: "K", Units: 2}, "ok", "", "ok")
	h.run(command{Op: "finish", ID: "D"})
	h.read(command{Op: "item", ID: "I"}, "D:K:8:5:stocked:R:1:2:8:0")
	h.expect(command{Op: "summary", ID: "A"}, nil, "ok", map[string]string{"Z": "1:2:1:4:0:8"})
}
