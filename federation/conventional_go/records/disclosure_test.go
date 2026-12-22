package records_test

import (
	"bytes"
	"testing"

	"network/group/records"
)

func TestLegacyPayloadAndRevocation(t *testing.T) {
	h := history{t: t, handle: records.Disclosure}
	h.unit()
	h.ok(command{Op: "collection", ID: "V", Site: "U", Actor: "Custodian", Day: 2})
	h.expect("filing", command{Op: "filing", ID: "F"}, "ok", "S:7:P:-:accepted:1:1:-")
	h.ok(command{Op: "capture", ID: "D", Ref: "V", Key: "F"})
	h.expect("filing", command{Op: "payload", ID: "F"}, "ok", original)
	h.ok(command{Op: "fetch", ID: "D"})
	h.step(command{Op: "extend", ID: "D", Day: 0}, "invalid", nil)
	h.step(command{Op: "extend", ID: "D", Day: 3}, "stale", nil)
	h.ok(command{Op: "extend", ID: "D", Day: 8})
	for _, kind := range []string{"full", "summary"} {
		h.ok(command{Op: "request", ID: kind, Ref: "D", Actor: "Reader", Kind: kind, Day: 8, Units: 2})
		h.ok(command{Op: "review", ID: kind, Actor: "Custodian"})
		h.expect("charter", command{Op: "sign", ID: kind, Ref: "M", Actor: "A", Site: "U", Key: "disclosure", Kind: "audit", Amount: 2}, "ok", "")
		h.ok(command{Op: "sign", ID: kind, Ref: "M", Actor: "A"})
		h.ok(command{Op: "view", ID: kind, Ref: kind, Actor: "Reader"})
		read := command{Op: "read", ID: kind, Actor: "Reader"}
		if kind == "full" {
			h.read(read, original)
		} else {
			h.step(read, "ok", map[string]string{"imports": "1:15:1", "wages": "1:100:20"})
		}
		h.ok(command{Op: "revoke", ID: kind, Actor: "Custodian"})
		h.step(read, "conflict", nil)
	}
}

func TestRetentionAndTickets(t *testing.T) {
	h := history{t: t, handle: records.Disclosure}
	h.unit()
	h.ok(command{Op: "collection", ID: "V", Site: "U", Actor: "Custodian", Day: 2})
	h.expect("filing", command{Op: "filing", ID: "G"}, "ok", "S:7:P:F:superseded:2:2:-")
	h.ok(command{Op: "capture", ID: "D", Ref: "V", Key: "G"})
	h.ok(command{Op: "lock", ID: "V"})
	source := command{Op: "payload", ID: "G"}
	fetch := command{Op: "fetch", ID: "D"}
	h.expect("filing", source, "offline", "")
	h.step(fetch, "deferred", nil)
	for _, bad := range []string{original, "2,S,2,7,F,0", "2,S,2,7,F,2;imports,Z,1,0,I", "2,S,2,8,F,1;credit,Z,1,0,I"} {
		h.expect("filing", source, "ok", bad)
		h.step(fetch, "corrupt", nil)
	}
	h.ok(command{Op: "advance", Day: 3})
	h.expect("filing", source, "ok", replacement)
	h.ok(fetch)
	h.read(command{Op: "document", ID: "D"}, "V:G:S:7:2:stored:5:0")
	req := command{Op: "request", ID: "Q", Ref: "D", Actor: "Reader", Kind: "summary", Day: 5, Units: 1}
	h.step(req, "conflict", nil)
	h.ok(command{Op: "unlock", ID: "V"})
	h.ok(req)
	h.ok(command{Op: "request", ID: "P", Ref: "D", Actor: "Reader", Kind: "full", Day: 5, Units: 2})
	h.ok(command{Op: "review", ID: "Q", Actor: "Custodian"})
	sign := command{Op: "sign", ID: "Q", Actor: "Auditor", Ref: "M"}
	grant := command{Op: "sign", ID: "Q", Actor: "Auditor", Ref: "M", Site: "U", Key: "disclosure", Kind: "audit", Amount: 1}
	h.expect("charter", grant, "lost", "")
	h.step(sign, "deferred", nil)
	h.expect("charter", grant, "ok", "")
	h.ok(sign)
	h.ok(command{Op: "advance", Day: 5})
	h.ok(command{Op: "hold", ID: "H", Ref: "D", Actor: "Law"})
	nominate := command{Op: "nominate", ID: "D", Actor: "Custodian"}
	h.step(nominate, "early", nil)
	issue := command{Op: "view", ID: "T", Ref: "Q", Actor: "Reader"}
	h.ok(issue)
	h.step(issue, "duplicate", nil)
	read := command{Op: "read", ID: "T", Actor: "Reader"}
	for range 2 {
		h.step(read, "ok", map[string]string{"clearing": "1:80:2", "credit": "2:1000000000012:4"})
	}
	h.read(command{Op: "access", ID: "Q"}, "D:Reader:summary:5:1:1:spent")
	h.ok(command{Op: "advance", Day: 6})
	h.step(read, "expired", nil)
	h.step(nominate, "held", nil)
	h.ok(command{Op: "release", ID: "H", Actor: "Law"})
	h.step(nominate, "pending", nil)
	h.ok(command{Op: "expire", ID: "P"})
	h.ok(nominate)
	h.read(command{Op: "inventory", ID: "V"}, "U:Custodian:2:open:1:0")
	h.step(command{Op: "hold", ID: "J", Ref: "D", Actor: "Law"}, "conflict", nil)
	h.step(command{Op: "erase", ID: "D", Actor: "Custodian"}, "separation", nil)
	h.ok(command{Op: "rescue", ID: "D", Actor: "Law"})
	h.ok(nominate)
	if !bytes.Contains(h.state, []byte(replacement)) {
		t.Fatal("missing payload before disposal")
	}
	h.ok(command{Op: "erase", ID: "D", Actor: "Law"})
	if bytes.Contains(h.state, []byte(replacement)) {
		t.Fatal("retained erased payload")
	}
	h.read(command{Op: "inventory", ID: "V"}, "U:Custodian:2:open:0:1")
	h.read(command{Op: "document", ID: "D"}, "V:G:S:7:2:erased:5:0")
	h.step(command{Op: "audit", ID: "D"}, "ok", map[string]string{"T": "Q:Reader:summary:5"})
	h.step(command{Op: "capture", ID: "E", Ref: "V", Key: "G"}, "duplicate", nil)
}
