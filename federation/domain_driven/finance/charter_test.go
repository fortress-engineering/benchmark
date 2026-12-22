package finance_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"network/group/finance"
	"network/wire"
)

type client struct {
	t        *testing.T
	handle   wire.Handler
	peer     wire.Call
	snapshot []byte
}

func (c *client) expect(cmd wire.Command, code string, rows map[string]string) {
	c.t.Helper()
	before := bytes.Clone(c.snapshot)
	next, got := c.handle(c.snapshot, cmd, c.peer)
	if got.Code != code || !reflect.DeepEqual(got.Rows, rows) {
		c.t.Fatalf("%+v returned %+v, want %s %v", cmd, got, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(before, next) {
		c.t.Fatalf("%+v changed payload", cmd)
	}
	c.snapshot = next
}

func (c *client) apply(commands ...wire.Command) {
	c.t.Helper()
	for _, cmd := range commands {
		c.expect(cmd, "ok", nil)
	}
}

func (c *client) check(op, id, expected string) {
	c.t.Helper()
	c.expect(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: expected})
}

func organization(t *testing.T) *client {
	c := &client{t: t, handle: finance.Charter}
	c.apply(wire.Command{Op: "company", ID: "A", Actor: "Owner", Kind: "EUR"},
		wire.Command{Op: "branch", ID: "U", Ref: "A", Actor: "Chief", Amount: 500},
		wire.Command{Op: "grant", ID: "M", Ref: "U", Actor: "Alice", Key: "Chief", Kind: "release", Amount: 300, Day: 10})
	return c
}

func storedTerms(t *testing.T, data []byte, id string) map[string]any {
	t.Helper()
	var saved struct {
		Mandates map[string]struct{ Terms map[string]any }
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved.Mandates[id].Terms
}

func TestMigrationAndDelegatedCharges(t *testing.T) {
	c := organization(t)
	sign := wire.Command{Op: "sign", ID: "1", Ref: "M", Key: "treasury", Site: "U", Actor: "Alice", Kind: "release", Amount: 100}
	c.apply(sign, sign)
	sign.Key = "other"
	c.apply(sign)
	c.expect(wire.Command{Op: "terms", ID: "absent"}, "upgrade", nil)
	c.expect(wire.Command{Op: "sponsor", ID: "M"}, "upgrade", nil)
	legacy := "U:Alice:release:300:10:active:200"
	c.check("permit", "M", legacy)
	pre := bytes.Clone(c.snapshot)
	if storedTerms(t, pre, "M") != nil {
		t.Fatal("generation one stored delegation terms")
	}
	c.apply(wire.Command{Op: "upgrade"})
	post := bytes.Clone(c.snapshot)
	if want := (map[string]any{"Parent": "", "MaxCount": float64(0), "Count": float64(2)}); !reflect.DeepEqual(storedTerms(t, post, "M"), want) {
		t.Fatal("incomplete migration of mandate fields")
	}
	c.check("permit", "M", legacy)
	c.snapshot = pre // interrupted installation then retry from the prior durable bytes
	c.apply(wire.Command{Op: "upgrade"})
	if !bytes.Equal(c.snapshot, post) {
		t.Fatal("inconsistent upgrade after interruption")
	}
	c.expect(wire.Command{Op: "upgrade"}, "conflict", nil)
	c.apply(wire.Command{Op: "grant", ID: "N", Ref: "U", Actor: "Bob", Key: "Chief", Kind: "release", Amount: 100, Day: 10},
		wire.Command{Op: "sponsor", ID: "S", Ref: "M", Actor: "Bob", Key: "Alice", Amount: 200, Units: 1, Day: 5})
	c.check("terms", "N", "-:0:0:100")
	child := wire.Command{Op: "sign", ID: "a/1", Ref: "S", Key: "treasury", Site: "U", Actor: "Bob", Kind: "release", Amount: 101}
	c.expect(child, "budget", nil)
	child.Amount = 100
	c.apply(child)
	child.ID = "2"
	c.expect(child, "quota", nil)
	c.check("terms", "M", "-:0:3:0")
	c.check("terms", "S", "M:1:1:100")
	c.check("usage", "U", "2:300:3")
	c.expect(wire.Command{Op: "audit", ID: "M"}, "ok", map[string]string{
		"treasury/1": "M:100:1", "other/1": "M:100:1", "treasury/a/1": "S:100:1",
	})
	c.apply(wire.Command{Op: "freeze", ID: "A"}, wire.Command{Op: "advance", Day: 8},
		wire.Command{Op: "revoke", ID: "M", Actor: "Owner"})
	c.expect(child, "conflict", nil)
	child.ID = "a/1"
	c.apply(child)
	child.Amount = 99
	c.expect(child, "disputed", nil)
	c.check("permit", "S", "U:Bob:release:200:5:active:100")
}

func TestOfficeChangesAffectNewSignatures(t *testing.T) {
	c := organization(t)
	sign := wire.Command{Op: "sign", ID: "1", Ref: "M", Key: "treasury", Site: "U", Actor: "Alice", Kind: "release", Amount: 301}
	c.apply(wire.Command{Op: "appoint", ID: "U", Actor: "Alice"}, wire.Command{Op: "cap", ID: "U", Amount: 100})
	c.expect(sign, "separation", nil)
	c.apply(wire.Command{Op: "appoint", ID: "U", Actor: "Bob"})
	c.expect(sign, "ceiling", nil)
	c.apply(wire.Command{Op: "advance", Day: 11}, wire.Command{Op: "halt", ID: "U"})
	c.expect(sign, "expired", nil)
	c.expect(wire.Command{Op: "revoke", ID: "M", Actor: "Chief"}, "denied", nil)
	c.apply(wire.Command{Op: "revoke", ID: "M", Actor: "Bob"})
}
