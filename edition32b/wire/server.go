package wire

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
)

func interrupt(e envelope, at string, code int) {
	if e.Cut == at {
		os.Exit(code)
	}
}

// Each request has exactly one top-level authority. Nested protocol
// requests commit independently under a strict, acyclic lock order.
func Run(merchant, warehouse Handler) {
	scanner := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	services := map[string]Handler{"merchant": merchant, "warehouse": warehouse, "bank": bank, "carrier": carrier}
	for name, h := range extensions {
		services[name] = h
	}
	var invoke func(envelope, string) Result
	invoke = func(e envelope, origin string) Result {
		fn, exists := services[e.Service]
		if !exists {
			return result("unknown")
		}
		if forbidden(e, origin) {
			return result("forbidden")
		}
		lock := acquire(e.Service + ".lock")
		defer lock.Close()
		prior := load(e.Service)
		called := false
		call := func(to string, c Command) Result {
			if called || !allowed(e.Service, to) {
				panic("invalid peer route")
			}
			called = true
			interrupt(e, "contact", 71)
			if e.Fault == "offline" {
				return result("offline")
			}
			reply := invoke(envelope{Command: c, Service: to, Format: e.Format}, e.Service)
			interrupt(e, "peer", 72)
			if e.Fault == "lost" {
				return result("lost")
			}
			return reply
		}
		next, r := fn(bytes.Clone(prior.Payload), e.Command, call)
		interrupt(e, "before", 73)
		if r.Code == "ok" && (!bytes.Equal(next, prior.Payload) || (prior.Format == 1 && e.Format != 1)) {
			commit(e.Service, prior, next, e)
		}
		return r
	}
	for scanner.Scan() {
		var e envelope
		if json.Unmarshal(scanner.Bytes(), &e) != nil {
			must(out.Encode(result("invalid")))
			continue
		}
		must(out.Encode(invoke(e, "")))
	}
	must(scanner.Err())
}

var extensions = map[string]Handler{}

func Register(service string, h Handler) {
	if (service != "supply" && service != "sales" && service != "service" && service != "plant" && service != "ledger" && service != "fleet" && service != "subscription" && service != "assurance" && service != "rental" && service != "scheduler" && service != "count") || h == nil || extensions[service] != nil {
		panic("unknown or duplicate service")
	}
	extensions[service] = h
}
func allowed(from, to string) bool {
	switch from {
	case "scheduler":
		switch to {
		case "merchant", "supply", "sales", "service", "plant", "fleet", "subscription", "assurance", "rental":
			return true
		}
		return false
	case "rental":
		return to == "merchant" || to == "sales" || to == "warehouse"
	case "assurance":
		return to == "merchant" || to == "service" || to == "plant" || to == "warehouse" || to == "sales"
	case "subscription":
		return to == "merchant" || to == "service"
	case "ledger":
		return to == "plant" || to == "service" || to == "sales" || to == "merchant"
	case "plant", "fleet", "count":
		return to == "warehouse"
	case "sales", "service":
		return to == "merchant" || to == "warehouse" || to == "carrier"
	case "supply":
		return to == "warehouse" || to == "merchant"
	case "merchant":
		return to == "bank" || to == "carrier" || to == "warehouse"
	}
	return false
}
