package fleet

import (
	"bytes"
	"testing"

	"network/wire"
)

type command = wire.Command
type fixture struct {
	t     *testing.T
	state []byte
	call  wire.Call
}

func (f *fixture) run(c command, want string) map[string]string {
	f.t.Helper()
	next, r := Handle(f.state, c, f.call)
	if r.Code != want {
		f.t.Fatalf("%+v got %+v, want %s", c, r, want)
	}
	if (want != "ok" || r.Rows != nil) && !bytes.Equal(f.state, next) {
		f.t.Fatalf("snapshot changed on %+v", c)
	}
	f.state = next
	return r.Rows
}

func (f *fixture) ok(commands ...command) {
	f.t.Helper()
	for _, c := range commands {
		if f.run(c, "ok") != nil {
			f.t.Fatalf("unexpected rows for %+v", c)
		}
	}
}

func (f *fixture) check(c command, want string) {
	f.t.Helper()
	rows := f.run(c, "ok")
	key := c.ID
	if c.Op == "path" {
		key = c.Site
	}
	if len(rows) != 1 || rows[key] != want {
		f.t.Fatalf("%+v got %v, want %s", c, rows, want)
	}
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t}
	f.ok(
		command{Op: "terminal", ID: "A", Kind: "cold", Units: 10},
		command{Op: "terminal", ID: "B", Kind: "cold", Units: 3},
		command{Op: "lane", ID: "L", Site: "A", Ref: "B", Day: 1, Tax: 100, Amount: 3},
		command{Op: "vehicle", ID: "V", Kind: "cold", Units: 10, Amount: 1},
		command{Op: "license", ID: "D", Kind: "local", Day: 100, Units: 200},
	)
	return f
}

func TestRouteTies(t *testing.T) {
	f := setup(t)
	f.ok(command{Op: "terminal", ID: "C", Kind: "cold", Units: 1},
		command{Op: "lane", ID: "P", Site: "B", Ref: "C", Day: 1, Amount: 2, Tax: 8},
		command{Op: "lane", ID: "Q", Site: "B", Ref: "C", Day: 1, Amount: 2, Tax: 1},
		command{Op: "lane", ID: "L0", Site: "A", Ref: "C", Day: 2, Amount: 5, Tax: 3})
	path := command{Op: "path", Site: "A", Ref: "C", Kind: "cold"}
	f.check(path, "2:5:108:L,P")
	f.ok(command{Op: "embargo", ID: "P"})
	f.check(path, "2:5:101:L,Q")
	f.ok(command{Op: "lane", ID: "Z", Site: "A", Ref: "C", Day: 2, Amount: 4, Tax: 50})
	f.check(path, "2:4:50:Z")
}

func run(id string, day int) command {
	return command{Op: "run", ID: id, Ref: "L", Key: "V", Actor: "D", Day: day}
}

func TestPlanning(t *testing.T) {
	f := setup(t)
	f.ok(run("a", 1), run("b", 7))
	f.run(run("c", 3), "hours")
	f.run(run("c", 2), "busy")
	f.ok(command{Op: "withdraw", ID: "b"}, run("c", 3), run("d", 8), command{Op: "advance", Day: 2})
	f.check(command{Op: "schedule", ID: "D"}, "local:100:200:200:3")
}

func (f *fixture) recover(op string, request command, replay string) {
	f.t.Helper()
	c := command{Op: op, ID: "X"}
	for _, code := range []string{"frozen", "offline", "lost", replay} {
		calls := 0
		f.call = func(service string, got command) wire.Result {
			calls++
			if service != "warehouse" || got != request {
				f.t.Fatalf("%s %+v want %+v", service, got, request)
			}
			return result(code)
		}
		want := "deferred"
		if code == "frozen" {
			want = code
		}
		if code == replay {
			want = "ok"
		}
		f.run(c, want)
		if calls != 1 {
			f.t.Fatalf("calls = %d", calls)
		}
	}
	f.call = nil
	f.ok(c)
}

func TestCustodyRecoveryAndLoss(t *testing.T) {
	f := setup(t)
	f.ok(run("T", 1),
		command{Op: "freight", ID: "Y", Ref: "T", SKU: "Fish", Kind: "dry", Units: 2, Amount: 1, Tax: 10, Day: 2},
		command{Op: "freight", ID: "X", Ref: "T", SKU: "Milk", Kind: "cold", Units: 3, Amount: 2, Tax: 100, Day: 2},
		command{Op: "commit", ID: "X"})
	f.run(command{Op: "cancel", ID: "X"}, "conflict")
	f.recover("reserve", command{Op: "reserve", ID: "W~X", Site: "A", SKU: "Milk", Units: 3}, "duplicate")
	f.recover("load", command{Op: "dispatch", ID: "W~X"}, "conflict")
	depart := command{Op: "depart", ID: "T", Actor: "D"}
	f.run(depart, "waiting")
	f.call = func(string, command) wire.Result { return result("ok") }
	f.ok(command{Op: "commit", ID: "Y"}, command{Op: "reserve", ID: "Y"}, command{Op: "load", ID: "Y"}, depart,
		command{Op: "advance", Day: 3},
		command{Op: "reading", ID: "r1", Ref: "T", Day: 1, Amount: 19},
		command{Op: "reading", ID: "r2", Ref: "T", Day: 1, Amount: 20},
		command{Op: "reading", ID: "r3", Ref: "T", Day: 3, Amount: 80})
	arrive := command{Op: "arrive", ID: "T", Actor: "R"}
	f.run(arrive, "gap")
	f.ok(command{Op: "reading", ID: "r4", Ref: "T", Day: 2, Amount: 40}, arrive,
		command{Op: "unload", ID: "X", Actor: "C", Units: 1})
	f.check(command{Op: "climate", ID: "T"}, "4:3:1:19:80")
	f.check(command{Op: "cargo", ID: "X"}, "T:Milk:3:6:quarantined:1:0:3:C:-")
	f.run(command{Op: "test", ID: "X", Actor: "C", Kind: "salvage"}, "forbidden")
	f.ok(command{Op: "test", ID: "X", Actor: "A", Kind: "salvage"})
	f.recover("receive", command{Op: "receive", ID: "W~X", Site: "B", SKU: "Milk", Units: 2}, "duplicate")
	unload := command{Op: "unload", ID: "Y", Actor: "C", Units: 2}
	f.run(unload, "capacity")
	f.ok(command{Op: "advance", Day: 4}, unload, command{Op: "finish", ID: "T"})
	f.check(command{Op: "cost", ID: "X"}, "77:100:1:2:102")
	f.check(command{Op: "cost", ID: "Y"}, "26:20:2:0:20")
	f.ok(command{Op: "claim", ID: "K", Ref: "X", Amount: 2, Actor: "F"}, command{Op: "seal", ID: "S", Ref: "B"}, command{Op: "settle", ID: "K", Actor: "I", Amount: 90})
	f.check(command{Op: "statement", ID: "S"}, "B:4:1:103:122:100:0:225")
	f.check(command{Op: "statement", ID: "S", Version: 1}, "B:4:1:103:122")
	f.check(command{Op: "economics", ID: "T"}, "103:122:100:90:135")
}
