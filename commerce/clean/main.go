package main

import (
	"network/internal/adapter"
	"network/wire"
)

func main() {
	wire.Register("supply", adapter.Supply)
	wire.Register("sales", adapter.Sales)
	wire.Register("service", adapter.Service)
	wire.Register("plant", adapter.Plant)
	wire.Register("ledger", adapter.Ledger)
	wire.Register("fleet", adapter.Fleet)
	wire.Register("subscription", adapter.Subscription)
	wire.Register("assurance", adapter.Assurance)
	wire.Register("rental", adapter.Rental)
	wire.Register("scheduler", adapter.Scheduler)
	wire.Register("count", adapter.Count)
	wire.Run(adapter.Merchant, adapter.Warehouse)
}
