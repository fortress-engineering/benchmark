package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/subscription"
	"network/wire"
)

type subscriptionPeers struct{ call wire.Call }

func (p subscriptionPeers) Device(serial string) (subscription.Device, application.Status) {
	result := p.call("service", wire.Command{Op: "device", ID: serial, Version: 2})
	if status := outcome(result); status != application.OK {
		return subscription.Device{}, status
	}
	fields := strings.Split(result.Rows[serial], ":")
	if len(fields) != 9 {
		return subscription.Device{}, application.Disputed
	}
	return subscription.Device{Order: fields[0], Owner: fields[2], Active: fields[5] == "active"}, application.OK
}

func (p subscriptionPeers) Entitlement(order string) (subscription.Entitlement, application.Status) {
	result := p.call("merchant", wire.Command{Op: "entitlement", ID: order, Version: 2})
	if status := outcome(result); status != application.OK {
		return subscription.Entitlement{}, status
	}
	fields := strings.Split(result.Rows[order], ":")
	if len(fields) != 5 {
		return subscription.Entitlement{}, application.Disputed
	}
	remaining, err := strconv.Atoi(fields[2])
	if err != nil {
		return subscription.Entitlement{}, application.Disputed
	}
	return subscription.Entitlement{SKU: fields[0], Remaining: remaining}, application.OK
}

func (p subscriptionPeers) Fund(invoice string, amount int) application.Status {
	status := outcome(p.call("merchant", wire.Command{Op: "fund", ID: "U~" + invoice, Amount: amount}))
	// The host reserves this namespace exclusively for immutable invoice receipts.
	if status == application.Duplicate {
		return application.OK
	}
	return status
}
