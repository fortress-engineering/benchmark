package rental_test

import (
	"bytes"
	"testing"

	"network/rental"
	"network/wire"
)

type scenario struct {
	t     *testing.T
	state []byte
}

type command = wire.Command

func (s *scenario) step(c command, code string, peer wire.Call) wire.Result {
	s.t.Helper()
	var called bool
	before := bytes.Clone(s.state)
	next, reply := rental.Handle(s.state, c, func(service string, q command) wire.Result {
		if peer == nil || called {
			s.t.Fatalf("unexpected %s call %+v", service, q)
		}
		called = true
		return peer(service, q)
	})
	if peer != nil && !called {
		s.t.Fatalf("missing peer call for %+v", c)
	}
	if reply.Code != code {
		s.t.Fatalf("%+v returned %+v, want %s", c, reply, code)
	}
	if (code != "ok" || reply.Rows != nil) && !bytes.Equal(before, next) {
		s.t.Fatalf("%+v changed snapshot", c)
	}
	s.state = next
	return reply
}

func (s *scenario) ok(commands ...command) {
	s.t.Helper()
	for _, c := range commands {
		if r := s.step(c, "ok", nil); r.Rows != nil {
			s.t.Fatalf("%+v returned rows", c)
		}
	}
}

func (s *scenario) read(c command, want string) {
	s.t.Helper()
	rows := s.step(c, "ok", nil).Rows
	key := c.ID
	if c.Op == "find" {
		key = c.Ref
	}
	s.assertRow(rows, key, want)
}

func (s *scenario) assertRow(rows map[string]string, key, want string) {
	s.t.Helper()
	if len(rows) != 1 || rows[key] != want {
		s.t.Fatalf("got %v, want %s = %s", rows, key, want)
	}
}

func (s *scenario) peer(service string, want command, code string) wire.Call {
	return func(got string, q command) wire.Result {
		if got != service || q != want {
			s.t.Fatalf("got %s %+v, want %s %+v", got, q, service, want)
		}
		return wire.Result{Code: code}
	}
}

func (s *scenario) recover(c command, service string, q command, replay string) {
	s.t.Helper()
	s.step(c, "deferred", s.peer(service, q, "lost"))
	s.step(c, "ok", s.peer(service, q, replay))
	s.ok(c)
}

func equipment(t *testing.T) *scenario {
	s := &scenario{t: t}
	s.ok(command{Op: "class", ID: "C", SKU: "Drill", Amount: 1001, Tax: 100, Units: 10, Day: 30},
		command{Op: "acquire", ID: "A", Ref: "C", Site: "S", Actor: "Sam"})
	s.recover(command{Op: "reserve", ID: "A"}, "warehouse", command{Op: "reserve", ID: "L~A", Site: "S", SKU: "Drill", Units: 1}, "duplicate")
	s.recover(command{Op: "commission", ID: "A"}, "warehouse", command{Op: "dispatch", ID: "L~A"}, "conflict")
	return s
}

func TestLostAcknowledgmentsAndCapital(t *testing.T) {
	s := equipment(t)
	s.ok(command{Op: "advance", Day: 4}, command{Op: "snapshot", ID: "Before", Site: "S"},
		command{Op: "inspect", ID: "A", Actor: "Eva", Kind: "fail"},
		command{Op: "work", ID: "J", Ref: "A", SKU: "Bit", Units: 2, Amount: 30, Actor: "Ted"})
	s.recover(command{Op: "secure", ID: "J"}, "warehouse", command{Op: "reserve", ID: "L~P~J", Site: "S", SKU: "Bit", Units: 2}, "duplicate")
	s.recover(command{Op: "install", ID: "J", Actor: "Ted"}, "warehouse", command{Op: "dispatch", ID: "L~P~J"}, "conflict")
	s.ok(command{Op: "advance", Day: 6}, command{Op: "certify", ID: "J", Actor: "Eva", Kind: "fail"},
		command{Op: "retire", ID: "A", Actor: "Lee", Amount: 500}, command{Op: "advance", Day: 30},
		command{Op: "snapshot", ID: "After", Site: "S"})
	s.read(command{Op: "value", ID: "A", Day: 4}, "1001:270:731:0:0")
	s.read(command{Op: "value", ID: "A", Day: 30}, "1001:450:551:500:-51")
	s.read(command{Op: "performance", ID: "A"}, "0:0:0:30:450:-480")
	s.read(command{Op: "capital", ID: "Before"}, "S:4:1:1001:270:731:0")
	s.read(command{Op: "capital", ID: "After"}, "S:30:0:0:0:0:-51")
}

func credit(service string, c command) wire.Result {
	if service != "sales" || c != (command{Op: "account", ID: "Buyer"}) {
		return wire.Result{Code: "missing"}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{"Buyer": "EUR:500:10:active:0:0:0"}}
}

func booked(t *testing.T) *scenario {
	s := equipment(t)
	s.step(command{Op: "renter", ID: "R", Ref: "Buyer", Amount: 500, Day: 20}, "ok", credit)
	s.ok(command{Op: "deposit", ID: "D", Ref: "R", Amount: 500},
		command{Op: "rate", ID: "T", Ref: "C", Amount: 100, Units: 4, Tax: 7},
		command{Op: "book", ID: "B", Ref: "A", Key: "T", Actor: "R", Day: 1, Units: 2})
	return s
}

func TestLateReturnAndBilling(t *testing.T) {
	s := booked(t)
	s.ok(command{Op: "advance", Day: 2})
	s.step(command{Op: "pickup", ID: "B", Actor: "R"}, "ok", credit)
	s.ok(command{Op: "extend", ID: "B", Units: 1}, command{Op: "advance", Day: 5})
	s.step(command{Op: "extend", ID: "B", Units: -1}, "late", nil)
	s.ok(command{Op: "return", ID: "B", Actor: "Sam", Units: 15})
	s.read(command{Op: "asset", ID: "A"}, "C:S:Sam:awaiting:1:1:15:0")
	s.read(command{Op: "wallet", ID: "R"}, "Buyer:20:500:500:300:200:0")
	s.ok(command{Op: "advance", Day: 7}, command{Op: "assess", ID: "B", Actor: "Eva", Kind: "damage", Amount: 10})
	s.read(command{Op: "invoice", ID: "B", Version: 1}, "300:400:21:10:731:300")
	s.step(command{Op: "settle", ID: "B"}, "balance", nil)
	s.ok(command{Op: "pay", ID: "P", Ref: "B", Actor: "R", Amount: 400}, command{Op: "retire", ID: "A", Actor: "Lee"})
	s.assertRow(s.step(command{Op: "lien", ID: "R"}, "ok", nil).Rows, "B", "31:2")
	s.read(command{Op: "invoice", ID: "B"}, "300:400:21:10:731:300:400:31")
	s.read(command{Op: "wallet", ID: "R"}, "Buyer:20:500:200:0:200:31")
	s.ok(command{Op: "pay", ID: "Q", Ref: "B", Actor: "R", Amount: 31})
	s.recover(command{Op: "settle", ID: "B"}, "merchant", command{Op: "fund", ID: "L~B", Amount: 731}, "duplicate")
	s.read(command{Op: "performance", ID: "A"}, "731:731:731:0:540:191")
}

func TestCalendarAndCredit(t *testing.T) {
	s := booked(t)
	s.step(command{Op: "find", Ref: "T", Site: "S", Day: 2, Units: 2}, "empty", nil)
	s.read(command{Op: "find", Ref: "T", Site: "S", Day: 3, Units: 3}, "A:0:5:300")
	s.ok(command{Op: "book", ID: "F", Ref: "A", Key: "T", Day: 3, Units: 3, Actor: "R"})
	s.step(command{Op: "extend", ID: "B", Units: 1}, "busy", nil)
	s.step(command{Op: "withdraw", ID: "W", Ref: "R", Amount: 1}, "funds", nil)
	s.step(command{Op: "pickup", ID: "B", Actor: "R"}, "credit", func(service string, q command) wire.Result {
		return wire.Result{Code: "ok", Rows: map[string]string{"Buyer": "USD:500:10:active:80:1:0"}}
	})
	s.ok(command{Op: "advance", Day: 20}, command{Op: "cancel", ID: "F", Actor: "R"})
	s.assertRow(s.step(command{Op: "calendar", ID: "A"}, "ok", nil).Rows, "B", "1:2:reserved")
	s.step(command{Op: "retire", ID: "A", Actor: "Lee"}, "busy", nil)
	s.ok(command{Op: "cancel", ID: "B", Actor: "R"}, command{Op: "withdraw", ID: "W", Ref: "R", Amount: 500})
	s.read(command{Op: "value", ID: "A", Day: 20}, "1001:901:100:0:0")
}
