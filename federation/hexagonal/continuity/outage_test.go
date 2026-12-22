package continuity_test

import (
	"network/group/continuity"
	"network/wire"
	"testing"
)

func (h *history) commission(id string) {
	h.t.Helper()
	h.do(cmd{Op: "commission", ID: id, Ref: "asset" + id, Actor: "boss", Kind: "power", Amount: 10},
		projection("assets", "register", "asset"+id, "pr:co:u:900:controller:active:1"))
}

func TestOverlappingCausesAndIsolation(t *testing.T) {
	h := history{t: t, handle: continuity.Outage}
	h.check(cmd{Op: "impact"}, "ok", rows{})
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		h.commission(id)
	}
	for _, edge := range []string{"ba", "ca", "db", "dc", "ed", "ec"} {
		h.do(cmd{Op: "depend", ID: edge[:1], Ref: edge[1:]})
	}
	h.check(cmd{Op: "critical", ID: "a"}, "ok", rows{"b": "1", "c": "1", "d": "2", "e": "2"})
	h.check(cmd{Op: "depend", ID: "a", Ref: "e"}, "cycle", nil)
	h.do(cmd{Op: "report", ID: "z", Ref: "a", Actor: "rep", Kind: "fire"})
	h.do(cmd{Op: "report", ID: "i", Ref: "c", Actor: "rep", Kind: "outage"})
	h.check(cmd{Op: "suspend", ID: "a"}, "busy", nil)
	h.check(cmd{Op: "suspend", ID: "b"}, "linked", nil)
	h.check(cmd{Op: "depend", ID: "e", Ref: "a"}, "busy", nil)
	h.check(cmd{Op: "impact"}, "ok", rows{"a": "z", "b": "z", "c": "i,z", "d": "i,z", "e": "i,z"})
	h.do(cmd{Op: "advance", Day: 10})
	h.read("ledger", "loss", "10:5:5:450")
	h.do(cmd{Op: "isolate", ID: "b", Ref: "a"})
	h.do(cmd{Op: "isolate", ID: "d", Ref: "b"})
	h.do(cmd{Op: "suspend", ID: "b"})
	h.do(cmd{Op: "advance", Day: 11})
	h.read("ledger", "loss", "11:4:4:490")
	h.read("facility", "b", "assetb:u:boss:10:power:suspended:9")
	h.do(cmd{Op: "reopen", ID: "b"})
	h.check(cmd{Op: "impact"}, "ok", rows{"a": "z", "c": "i,z", "d": "i,z", "e": "i,z"})
}

func TestResponseAndCredentialBoundary(t *testing.T) {
	h := history{t: t, handle: continuity.Outage}
	for _, id := range []string{"a", "b"} {
		h.commission(id)
		h.do(cmd{Op: "report", ID: id, Ref: id, Actor: "rep", Kind: "outage"})
		h.do(cmd{Op: "triage", ID: id, Actor: "boss", Units: 20})
	}
	h.do(cmd{Op: "advance", Day: 24})
	h.check(cmd{Op: "overdue"}, "ok", rows{"a": "3", "b": "3"})
	dispatch := cmd{Op: "dispatch", ID: "a", Ref: "tech", Key: "cert"}
	cert := projection("roster", "credential", "cert", "tech:power:1:current")
	h.check(dispatch, "deferred", nil, exchange{"roster", cert.request, wire.Result{Code: "offline"}})
	h.do(dispatch, cert)
	h.do(cmd{Op: "recall", ID: "a", Actor: "boss"})
	h.read("event", "a", "a:rep:1:assessed:20:-:0:0")
	h.do(dispatch, cert)
	h.do(cmd{Op: "begin", ID: "a", Ref: "tech"})
	h.do(cmd{Op: "restore", ID: "a", Ref: "tech", Amount: 999999})
	dispatch.ID = "b"
	h.check(dispatch, "busy", nil, cert)
	h.check(cmd{Op: "verify", ID: "a", Actor: "rep", Kind: "pass"}, "separation", nil)
	h.do(cmd{Op: "verify", ID: "a", Actor: "qa", Kind: "retry"})
	h.check(cmd{Op: "restore", ID: "a", Ref: "tech", Amount: 2}, "invalid", nil)
	h.do(cmd{Op: "restore", ID: "a", Ref: "tech", Amount: 1})
	h.do(cmd{Op: "verify", ID: "a", Actor: "qa", Kind: "pass"})
	h.do(dispatch, cert)
	h.do(cmd{Op: "recall", ID: "b", Actor: "boss"})
	h.do(cmd{Op: "advance", Day: 25})
	h.check(dispatch, "expired", nil, cert)
	h.read("finding", "a", "asseta:u:1:24:3:1000000:230")
	h.check(cmd{Op: "finding", ID: "a", Version: 1}, "ok", rows{"a": "asseta:u:1:24:3:1000000"})
	h.check(cmd{Op: "overdue"}, "ok", rows{"b": "4"})
}

func TestCorruptPayloadFailsClosed(t *testing.T) {
	h := history{t: t, handle: continuity.Outage}
	h.commission("a")
	h.data[len(h.data)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("corrupt state accepted")
		}
	}()
	continuity.Outage(h.data, cmd{Op: "ledger"}, nil)
}
