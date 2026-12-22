package rental

import (
	"strings"

	"network/wire"
)

func contact(call wire.Call, service string, c wire.Command) wire.Result {
	reply := call(service, c)
	if reply.Code == "offline" || reply.Code == "lost" {
		return result("deferred")
	}
	return reply
}

func checkCredit(call wire.Call, buyer string) wire.Result {
	reply := contact(call, "sales", wire.Command{Op: "account", ID: buyer})
	if reply.Code != "ok" {
		return reply
	}
	// Currency, limit, terms, status, exposure, past due, realized FX.
	fields := strings.Split(reply.Rows[buyer], ":")
	if len(fields) != 7 || fields[3] != "active" || fields[5] != "0" {
		return result("credit")
	}
	return result("ok")
}

// Rental owns these warehouse IDs exclusively. A repeated reservation or
// terminal dispatch acknowledges the original action after a lost reply.
func reserveStock(call wire.Call, id, site, sku string, units int) wire.Result {
	reply := contact(call, "warehouse", wire.Command{Op: "reserve", ID: id, Site: site, SKU: sku, Units: units})
	if reply.Code == "duplicate" {
		return result("ok")
	}
	return reply
}

func dispatchStock(call wire.Call, id string) wire.Result {
	reply := contact(call, "warehouse", wire.Command{Op: "dispatch", ID: id})
	if reply.Code == "conflict" {
		return result("ok")
	}
	return reply
}
