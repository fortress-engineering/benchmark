package capital_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/capital"
	"network/wire"
)

type cmd = wire.Command

type session struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
}

func (s *session) check(c cmd, code string, rows map[string]string, call wire.Call) {
	s.t.Helper()
	before := bytes.Clone(s.state)
	next, got := s.handler(s.state, c, call)
	if got.Code != code || !reflect.DeepEqual(rows, got.Rows) {
		s.t.Fatalf("%+v gave %+v, expected %q %#v", c, got, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(next, before) {
		s.t.Fatalf("unexpected write for %+v", c)
	}
	s.state = next
}

func (s *session) local(c cmd, code string) { s.t.Helper(); s.check(c, code, nil, nil) }
func (s *session) view(op, id, value string) {
	s.t.Helper()
	s.check(cmd{Op: op, ID: id}, "ok", map[string]string{id: value}, nil)
}
func (s *session) remote(c cmd, service string, request cmd, answer, value, code string) {
	s.t.Helper()
	calls := 0
	s.check(c, code, nil, func(got string, q cmd) wire.Result {
		calls++
		if got != service || q != request {
			s.t.Fatalf("unexpected peer %s %+v, want %s %+v", got, q, service, request)
		}
		result := wire.Result{Code: answer}
		if value != "" {
			result.Rows = map[string]string{q.ID: value}
		}
		return result
	})
	if calls != 1 {
		s.t.Fatalf("%+v made %d calls", c, calls)
	}
}

func TestFundingRetryAndCashPriority(t *testing.T) {
	s := session{t: t, handler: capital.Factor}
	s.remote(cmd{Op: "line", ID: "F", Actor: "U", Site: "S", Amount: 600, Units: 8000, Tax: 100}, "charter", cmd{Op: "unit", ID: "S"}, "ok", "Co:Boss:600:active", "ok")
	s.local(cmd{Op: "cap", ID: "D", Ref: "F", Key: "B", Amount: 500}, "ok")
	inv := cmd{Op: "receivable", ID: "I"}
	s.remote(cmd{Op: "application", ID: "L", Ref: "D", Key: "I", Actor: "R"}, "sales", inv, "ok", "Sale:B:960:1000:4:70:80:81:open", "ok")
	approval := cmd{Op: "approve", ID: "L", Actor: "U", Ref: "M", Amount: 150}
	signature := cmd{Op: "sign", ID: "L", Ref: "M", Actor: "U", Site: "S", Key: "factor", Kind: "release", Amount: 150}
	s.remote(approval, "charter", signature, "lost", "", "deferred")
	s.view("facility", "F", "S:Co:U:600:8000:100:available:0")
	s.remote(approval, "charter", signature, "ok", "", "ok")
	s.view("debtor", "D", "F:B:500:150")
	s.local(cmd{Op: "freeze", ID: "F"}, "ok")
	s.remote(cmd{Op: "fund", ID: "L", Ref: "W"}, "treasury", cmd{Op: "wire", ID: "W"}, "ok", "Corr:150:1:8:Maker:M:A:final", "ok")
	s.check(cmd{Op: "loan", ID: "L", Version: 1}, "ok", map[string]string{"L": "D:I:R:1000:80:4:8000:100:736:live"}, nil)
	s.local(cmd{Op: "advance", Day: 5}, "ok")
	collect := cmd{Op: "collect", ID: "C", Ref: "L"}
	s.remote(collect, "sales", inv, "offline", "", "deferred")
	s.view("exposure", "L", "150:8:80:0:0")
	s.remote(collect, "sales", inv, "ok", "Sale:B:960:1000:4:73:83:84:open", "ok")
	s.view("recovery", "C", "L:5:-:3:3:0:0")
	s.local(cmd{Op: "age", ID: "L"}, "ok")
	s.local(cmd{Op: "advance", Day: 6}, "ok")
	s.remote(cmd{Op: "collect", ID: "X", Ref: "L"}, "sales", inv, "ok", "Sale:B:960:1000:4:99:110:111:open", "ok")
	s.view("recovery", "X", "L:6:-:27:7:20:0")
	s.local(cmd{Op: "advance", Day: 8}, "ok")
	s.view("exposure", "L", "130:2:110:0:0")
	s.local(cmd{Op: "recourse", ID: "C", Ref: "L", Key: "Q"}, "duplicate")
	s.local(cmd{Op: "recourse", ID: "Y", Ref: "L", Key: "W"}, "duplicate")
	s.remote(cmd{Op: "recourse", ID: "Y", Ref: "L", Key: "Q"}, "treasury", cmd{Op: "wire", ID: "Q"}, "ok", "Corr:160:0:15:Maker:M:A:final", "ok")
	s.view("recovery", "Y", "L:8:Q:160:2:130:28")
	s.local(cmd{Op: "release", ID: "L"}, "ok")
	s.local(cmd{Op: "advance", Day: 50}, "ok")
	s.view("exposure", "L", "0:0:110:28:0")
	s.view("loan", "L", "D:I:R:1000:80:4:8000:100:736:released:150:W:1")
	s.view("debtor", "D", "F:B:500:0")
}

func TestReconciliationAndRetry(t *testing.T) {
	s := session{t: t, handler: capital.Control}
	s.check(cmd{Op: "queue"}, "ok", map[string]string{}, nil)
	s.remote(cmd{Op: "import", ID: "W", Actor: "R"}, "treasury", cmd{Op: "wire", ID: "W"}, "ok", "F:150:1:8:Maker:M:A:final", "ok")
	s.view("statement", "W", "1:F:150:Maker:R:unmatched:0:0:-150")
	evidence := cmd{Op: "evidence", ID: "one", Ref: "W", Kind: "advance", Key: "L", Actor: "R"}
	loan := cmd{Op: "loan", ID: "L"}
	s.remote(evidence, "factor", loan, "ok", "D:I:R:1000:80:4:8000:100:736:approved:150:-:0", "waiting")
	s.remote(evidence, "factor", loan, "ok", "D:I:R:1000:80:4:8000:100:736:released:150:W:1", "ok")
	s.view("statement", "W", "1:F:150:Maker:R:matched:1:150:0")
	s.remote(cmd{Op: "evidence", ID: "two", Ref: "W", Kind: "duty", Key: "D", Actor: "R"}, "customs", cmd{Op: "payment", ID: "D"}, "ok", "dec:W:93:A", "ok")
	s.view("statement", "W", "1:F:150:Maker:R:flagged:2:243:93")
	s.local(cmd{Op: "open", ID: "C", Ref: "W", Actor: "I", Day: 2}, "ok")
	s.local(cmd{Op: "advance", Day: 5}, "ok")
	s.local(cmd{Op: "escalate", ID: "C", Actor: "J"}, "ok")
	s.check(cmd{Op: "queue"}, "ok", map[string]string{"C": "W:3:2"}, nil)
	s.local(cmd{Op: "reject", ID: "C", Ref: "two", Actor: "J"}, "ok")
	s.view("statement", "W", "1:F:150:Maker:R:investigating:1:150:0")
	s.local(cmd{Op: "resolve", ID: "C", Actor: "J"}, "ok")
	s.local(cmd{Op: "approve", ID: "W", Actor: "I"}, "separation")
	s.local(cmd{Op: "approve", ID: "W", Actor: "V"}, "remedy")
	s.local(cmd{Op: "action", ID: "two", Actor: "K", Ref: "T"}, "ok")
	s.view("ticket", "T", "two:K:1")
	s.local(cmd{Op: "approve", ID: "W", Actor: "V"}, "ok")
	s.local(cmd{Op: "propose", ID: "P", Actor: "A"}, "ok")
	s.local(cmd{Op: "import", ID: "other", Actor: "R"}, "pending")
	seal := cmd{Op: "seal", ID: "P", Actor: "Z", Ref: "M", Site: "S"}
	sign := cmd{Op: "sign", Key: "control", Kind: "audit", Amount: 1, ID: "P", Actor: "Z", Ref: "M", Site: "S"}
	s.remote(seal, "charter", sign, "lost", "", "deferred")
	s.check(cmd{Op: "period"}, "ok", map[string]string{"current": "1:5:P"}, nil)
	s.remote(seal, "charter", sign, "ok", "", "ok")
	s.view("register", "P", "1:A:1:1:150:sealed")
	s.check(cmd{Op: "period"}, "ok", map[string]string{"current": "2:5:-"}, nil)
	s.check(cmd{Op: "history", ID: "P"}, "ok", map[string]string{"one": "W:advance:150:accepted", "two": "W:duty:93:referred"}, nil)
}

func TestSnapshotCorruption(t *testing.T) {
	s := session{t: t, handler: capital.Control}
	s.local(cmd{Op: "advance", Day: 2}, "ok")
	s.state[len(s.state)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted damaged storage")
		}
	}()
	capital.Control(s.state, cmd{Op: "period"}, nil)
}
