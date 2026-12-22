package wire

import (
	"encoding/json"
	"fmt"
	"os"
)

// Deterministic independent counterparties. One bank keeps an ordered
// record of transfers, the other a keyed register. Never mix physical
// representations in a directory. Both accept the same wire requests.
type transfer struct {
	ID, Kind string
	Amount   int
}

func bank(data []byte, c Command, _ Call) ([]byte, Result) {
	var log []transfer
	entries := map[string]transfer{}
	journal := os.Getenv("NETWORK_BANK") == "journal"
	if len(data) > 0 {
		if journal {
			must(json.Unmarshal(data, &log))
			for _, v := range log {
				entries[v.ID] = v
			}
		} else {
			must(json.Unmarshal(data, &entries))
		}
	}
	prior, ok := entries[c.ID]
	if c.Op == "audit" {
		rows := map[string]string{}
		for k, v := range entries {
			rows[k] = fmt.Sprintf("%s:%d", v.Kind, v.Amount)
		}
		return data, Result{"ok", rows}
	}
	if c.Op != "send" && c.Op != "reconcile" {
		return data, result("unknown")
	}
	payment := transfer{c.ID, c.Kind, c.Amount}
	if ok {
		if prior != payment {
			return data, result("disputed")
		}
		return data, result("ok")
	}
	if c.Op == "reconcile" {
		return data, result("unmatched")
	}
	var next []byte
	var err error
	if journal {
		next, err = json.Marshal(append(log, payment))
	} else {
		entries[c.ID] = payment
		next, err = json.Marshal(entries)
	}
	must(err)
	return next, result("ok")
}

type parcel struct {
	Ref, Site string
	Units     int
	Delivered bool
}

func carrier(data []byte, c Command, _ Call) ([]byte, Result) {
	parcels := map[string]parcel{}
	if len(data) > 0 {
		must(json.Unmarshal(data, &parcels))
	}
	v, exists := parcels[c.ID]
	switch c.Op {
	case "book":
		if exists && (v.Ref != c.Ref || v.Site != c.Site || v.Units != c.Units) {
			return data, result("disputed")
		}
		if !exists {
			parcels[c.ID] = parcel{Ref: c.Ref, Site: c.Site, Units: c.Units}
		}
	case "deliver":
		if !exists {
			return data, result("missing")
		}
		v.Delivered = true
		parcels[c.ID] = v
	case "track":
		if !exists {
			return data, result("missing")
		}
		if !v.Delivered {
			return data, result("waiting")
		}
		return data, result("ok")
	case "audit":
		rows := map[string]string{}
		for k, p := range parcels {
			rows[k] = fmt.Sprintf("%s:%s:%d:%t", p.Ref, p.Site, p.Units, p.Delivered)
		}
		return data, Result{"ok", rows}
	default:
		return data, result("unknown")
	}
	next, err := json.Marshal(parcels)
	must(err)
	return next, result("ok")
}
