package main

import (
	"network/adapters/host"
	"network/adapters/local"
	"network/assurance"
	"network/count"
	"network/depot"
	"network/fleet"
	"network/ledger"
	"network/merchant"
	"network/plant"
	"network/rental"
	"network/sales"
	"network/scheduler"
	"network/subscription"
	"network/supply"
	"network/warehouse"
	"network/wire"
)

func runMerchant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[merchant.Register]{Bytes: previous, Fresh: merchant.New}
	result := host.Merchant(store, c, call)
	return store.Bytes, result
}

func runWarehouse(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[warehouse.Inventory]{Bytes: previous, Fresh: warehouse.New}
	result := host.Warehouse(store, c)
	return store.Bytes, result
}

func runSupply(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[supply.Office]{Bytes: previous, Fresh: supply.New}
	result := host.Supply(store, c, call)
	return store.Bytes, result
}

func runSales(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[sales.Office]{Bytes: previous, Fresh: sales.New}
	result := host.Sales(store, c, call)
	return store.Bytes, result
}

func runService(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[depot.Depot]{Bytes: previous, Fresh: depot.New}
	result := host.Service(store, c, call)
	return store.Bytes, result
}

func runPlant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[plant.Factory]{Bytes: previous, Fresh: plant.New}
	result := host.Plant(store, c, call)
	return store.Bytes, result
}

func runLedger(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[ledger.Books]{Bytes: previous, Fresh: ledger.New}
	result := host.Ledger(store, c, call)
	return store.Bytes, result
}

func runFleet(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[fleet.Fleet]{Bytes: previous, Fresh: fleet.New}
	result := host.Fleet(store, c, call)
	return store.Bytes, result
}

func runSubscription(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[subscription.Register]{Bytes: previous, Fresh: subscription.New}
	result := host.Subscription(store, c, call)
	return store.Bytes, result
}

func runAssurance(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[assurance.Office]{Bytes: previous, Fresh: assurance.New}
	result := host.Assurance(store, c, call)
	return store.Bytes, result
}

func runRental(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[rental.Register]{Bytes: previous, Fresh: rental.New}
	result := host.Rental(store, c, call)
	return store.Bytes, result
}

func runScheduler(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[scheduler.Office]{Bytes: previous, Fresh: scheduler.New}
	result := host.Scheduler(store, c, call)
	return store.Bytes, result
}

func runCount(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := &local.Snapshot[count.Office]{Bytes: previous, Fresh: count.New}
	result := host.Count(store, c, call)
	return store.Bytes, result
}

func main() {
	wire.Register("scheduler", runScheduler)
	wire.Register("count", runCount)
	wire.Register("rental", runRental)
	wire.Register("assurance", runAssurance)
	wire.Register("subscription", runSubscription)
	wire.Register("fleet", runFleet)
	wire.Register("ledger", runLedger)
	wire.Register("plant", runPlant)
	wire.Register("service", runService)
	wire.Register("sales", runSales)
	wire.Register("supply", runSupply)
	wire.Run(runMerchant, runWarehouse)
}
