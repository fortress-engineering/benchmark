package host

import (
	"bytes"
	"testing"

	"network/adapters/local"
	"network/merchant"
	"network/warehouse"
	"network/wire"
)

func TestDockAfterLostReply(t *testing.T) {
	stock := &local.Snapshot[warehouse.Inventory]{Fresh: warehouse.New}
	orders := &local.Snapshot[merchant.Register]{Fresh: merchant.New}
	Warehouse(stock, wire.Command{Op: "site", ID: "s", Units: 3})
	Merchant(orders, wire.Command{Op: "order", ID: "o", Units: 2, Amount: 40, Tax: 4, SKU: "x"}, nil)
	Merchant(orders, wire.Command{Op: "request", ID: "r", Ref: "o", Units: 1, Actor: "a", Site: "s"}, nil)
	before := bytes.Clone(orders.Bytes)
	calls := 0
	peer := func(service string, c wire.Command) wire.Result {
		if service != "warehouse" {
			t.Fatal(service)
		}
		calls++
		result := Warehouse(stock, c)
		if calls == 1 {
			return wire.Result{Code: "lost"}
		}
		return result
	}
	collect := wire.Command{Op: "collect", ID: "r"}
	if r := Merchant(orders, collect, peer); r.Code != "deferred" || !bytes.Equal(before, orders.Bytes) {
		t.Fatal(r)
	}
	Warehouse(stock, wire.Command{Op: "inspect", ID: "r", Kind: "release", Actor: "b"})
	Merchant(orders, collect, peer)
	Merchant(orders, collect, peer)
	Merchant(orders, wire.Command{Op: "confirm", ID: "r", Actor: "c"}, peer)
	if calls != 3 || stock.Load().Facilities["s"].Space != 2 {
		t.Fatal("duplicate effects")
	}
	for v, want := range map[int]string{1: "o:s:1:20:2:approved", 2: "o:s:1:20:2:approved:release:a:b:c"} {
		r := Merchant(orders, wire.Command{Op: "return", ID: "r", Version: v}, nil)
		if r.Rows["r"] != want {
			t.Fatal(r)
		}
	}
}
