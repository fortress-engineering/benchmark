package main

import (
	"bytes"
	"fmt"
	"network/wire"
	"reflect"
	"testing"
)

type plantCmd = wire.Command

type factoryTest struct {
	t                   *testing.T
	data, warehouseData []byte
	fault               string
	calls               int
}

func (s *factoryTest) peer(name string, c plantCmd) wire.Result {
	s.calls++
	if name != "warehouse" || c.ID != "M~J" {
		s.t.Fatal(name, c)
	}
	if s.fault == "offline" {
		return wire.Result{Code: "offline"}
	}
	var r wire.Result
	s.warehouseData, r = warehouse(s.warehouseData, c, nil)
	if s.fault == "lost" {
		if r.Code != "ok" {
			s.t.Fatal(c, r)
		}
		return wire.Result{Code: "lost"}
	}
	return r
}

func (s *factoryTest) run(c plantCmd, want string) {
	s.t.Helper()
	before := s.calls
	next, r := plant(s.data, c, s.peer)
	if r.Code != want || r.Rows != nil || s.calls > before+1 || want != "ok" && !bytes.Equal(s.data, next) {
		s.t.Fatalf("%+v returned %+v, want %s", c, r, want)
	}
	s.data = next
}

func (s *factoryTest) ok(commands ...plantCmd) {
	s.t.Helper()
	for _, c := range commands {
		s.run(c, "ok")
	}
}

func (s *factoryTest) retry(op string) {
	s.t.Helper()
	before := s.calls
	c := plantCmd{Op: op, ID: "J"}
	for _, fault := range []string{"offline", "lost"} {
		s.fault = fault
		s.run(c, "deferred")
	}
	s.fault = ""
	s.ok(c, c)
	if s.calls != before+3 {
		s.t.Fatal(op, s.calls-before)
	}
}

func (s *factoryTest) read(c plantCmd, want map[string]string) {
	s.t.Helper()
	next, r := plant(s.data, c, nil)
	if !bytes.Equal(next, s.data) || r.Code != "ok" || !reflect.DeepEqual(r.Rows, want) {
		s.t.Fatalf("%+v got %+v want %+v", c, r, want)
	}
}

func TestPlantEngineeringLimits(t *testing.T) {
	s := factoryTest{t: t}
	s.run(plantCmd{Op: "advance", Day: 365001}, "stale")
	s.ok(plantCmd{Op: "recipe", ID: "R", SKU: "Y", Actor: "A", Units: 600})
	s.run(plantCmd{Op: "approve", ID: "R", Actor: "B"}, "empty")
	expected := map[string]string{}
	for i := 0; i < 16; i++ {
		key := fmt.Sprint(i)
		s.ok(plantCmd{Op: "ingredient", Ref: "R", ID: key, SKU: key, Units: 100, Amount: 100000, Tax: 5000})
		expected[key] = key + ":150000:15000000000"
	}
	s.run(plantCmd{Op: "ingredient", Ref: "R", ID: "Extra", SKU: "X", Units: 1, Amount: 1}, "limit")
	s.ok(plantCmd{Op: "approve", ID: "R", Actor: "B"},
		plantCmd{Op: "shift", ID: "S", Site: "Z", Actor: "T", Day: 1, Units: 600000, Amount: 1000000},
		plantCmd{Op: "plan", ID: "J", Ref: "R", Key: "S", Units: 1000, Day: 1, Actor: "P"})
	s.run(plantCmd{Op: "plan", ID: "K", Ref: "R", Key: "S", Units: 1, Day: 1, Actor: "P"}, "capacity")
	s.ok(plantCmd{Op: "recipe", ID: "Next", SKU: "Y", Actor: "A", Units: 1},
		plantCmd{Op: "ingredient", Ref: "Next", ID: "X", SKU: "X", Units: 1, Amount: 1, Tax: 1},
		plantCmd{Op: "approve", ID: "Next", Actor: "B"})
	s.read(plantCmd{Op: "standard", ID: "R", Units: 1000}, expected)
	s.read(plantCmd{Op: "standard", ID: "Next", Units: 1}, map[string]string{"X": "X:2:2"})
	s.run(plantCmd{Op: "plan", ID: "K", Ref: "R", Key: "S", Units: 1, Day: 1, Actor: "P"}, "conflict")
	s.ok(plantCmd{Op: "scrapplan", ID: "J", Actor: "P"})
	s.read(plantCmd{Op: "load", ID: "S"}, map[string]string{"S": "Z:T:1:600000:600000:1000000"})
}

func TestPlantRecoveryAndCost(t *testing.T) {
	for _, yield := range []int{197, 196, 0} {
		t.Run(fmt.Sprint(yield), func(t *testing.T) {
			s := factoryTest{t: t}
			for _, c := range []plantCmd{{Op: "site", ID: "Z", Units: 197}, {Op: "receive", ID: "I", Site: "Z", SKU: "X", Units: 197}} {
				var r wire.Result
				s.warehouseData, r = warehouse(s.warehouseData, c, nil)
				if r.Code != "ok" {
					t.Fatal(r)
				}
			}
			s.ok(plantCmd{Op: "recipe", ID: "R", SKU: "Y", Actor: "A", Units: 1},
				plantCmd{Op: "ingredient", Ref: "R", ID: "X", SKU: "X", Units: 1, Amount: 4},
				plantCmd{Op: "approve", ID: "R", Actor: "B"},
				plantCmd{Op: "shift", ID: "S", Site: "Z", Actor: "T", Day: 2, Units: 197, Amount: 2},
				plantCmd{Op: "plan", ID: "J", Ref: "R", Key: "S", Units: 197, Day: 2, Actor: "P"},
				plantCmd{Op: "slip", ID: "J", Ref: "J", Key: "X", Actor: "L", Units: 197, Amount: 3})
			s.run(plantCmd{Op: "scrapplan", ID: "J", Actor: "P"}, "conflict")
			s.retry("secure")
			s.run(plantCmd{Op: "consume", ID: "J"}, "early")
			s.read(plantCmd{Op: "trace", ID: "L"}, map[string]string{})
			s.ok(plantCmd{Op: "advance", Day: 2})
			s.retry("consume")
			s.read(plantCmd{Op: "need", ID: "J"}, map[string]string{"X": "X:197:197:197"})
			s.ok(plantCmd{Op: "start", ID: "J", Actor: "T"}, plantCmd{Op: "pause", ID: "J", Actor: "T", Kind: "power"}, plantCmd{Op: "advance", Day: 5})
			s.read(plantCmd{Op: "disruption", ID: "J"}, map[string]string{"J": "0:0:1:3"})
			s.ok(plantCmd{Op: "resume", ID: "J", Actor: "M"}, plantCmd{Op: "finish", ID: "J", Actor: "T", Units: yield, Amount: 190}, plantCmd{Op: "books", ID: "Old", Site: "Z"})
			verdict := plantCmd{Op: "verdict", ID: "J", Actor: "V"}
			if yield > 0 {
				s.ok(plantCmd{Op: "sample", ID: "A", Ref: "J", Actor: "Q", Units: 49, Tax: 1})
				s.run(plantCmd{Op: "verdict", ID: "J", Actor: "Q"}, "forbidden")
				if yield == 197 {
					s.run(verdict, "sample")
					s.ok(plantCmd{Op: "sample", ID: "B", Ref: "J", Actor: "U", Units: 1})
				}
				s.ok(verdict)
				rejection := "forbidden"
				if yield == 197 {
					rejection = "conflict"
				}
				s.run(plantCmd{Op: "post", ID: "E", Ref: "J", Actor: "V"}, rejection)
			}
			want, variance := "0:971:591:380", "1182:-197:-14:971:0:0:971:3"
			if yield == 197 {
				s.retry("store")
				s.read(plantCmd{Op: "trace", ID: "L"}, map[string]string{"J": "Y:197:stocked:196:196"})
				_, r := warehouse(s.warehouseData, plantCmd{Op: "stock", Site: "Z", SKU: "Y"}, nil)
				if r.Rows["Y"] != "196:0:0:0:1:open" {
					t.Fatal(r)
				}
				want, variance = "971:0:591:380", "1182:-197:-14:971:4:187:0:3"
			}
			s.read(plantCmd{Op: "variance", ID: "J"}, map[string]string{"J": variance})
			s.ok(plantCmd{Op: "post", ID: "E", Ref: "J", Actor: "B"}, plantCmd{Op: "books", ID: "New", Site: "Z"})
			s.run(plantCmd{Op: "post", ID: "F", Ref: "J", Actor: "B"}, "duplicate")
			s.read(plantCmd{Op: "entry", ID: "E"}, map[string]string{"E": "J:5:B:" + want})
			s.read(plantCmd{Op: "report", ID: "New"}, map[string]string{"New": "Z:5:" + want + ":0"})
			s.read(plantCmd{Op: "report", ID: "Old"}, map[string]string{"Old": "Z:5:0:0:0:0:971"})
			s.read(plantCmd{Op: "report", ID: "Old", Version: 1}, map[string]string{"Old": "Z:5:0:0:0:0"})
		})
	}
}
