package main

import (
	"encoding/json"
	"fmt"
	"network/wire"
)

type returnReceipt struct {
	Sender                  string
	Serial, Protocol        int
	Payload, Status, Reason string
}

func bureau(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	entries := map[string]returnReceipt{}
	if len(previous) > 0 {
		if err := json.Unmarshal(previous, &entries); err != nil || entries == nil {
			panic("invalid bureau receipts")
		}
	}
	reply := func(code string) ([]byte, wire.Result) { return previous, wire.Result{Code: code} }
	v, exists := entries[c.ID]
	switch c.Op {
	case "receive":
		if exists {
			if v.Sender != c.Ref || v.Serial != c.Amount || v.Protocol != c.Version || v.Payload != c.SKU {
				return reply("disputed")
			}
			return reply("ok")
		}
		if c.Version != 1 && c.Version != 2 {
			return reply("invalid")
		}
		for _, e := range entries {
			if e.Sender == c.Ref && e.Serial == c.Amount {
				return reply("duplicate")
			}
		}
		v = returnReceipt{c.Ref, c.Amount, c.Version, c.SKU, "pending", "-"}
	case "status", "inspect":
		if !exists {
			return reply("missing")
		}
		text := v.Status + ":" + v.Reason
		if c.Op == "inspect" {
			text = fmt.Sprintf("%s:%d:%d:%s", v.Sender, v.Serial, v.Protocol, v.Payload)
		}
		return previous, wire.Result{Code: "ok", Rows: map[string]string{c.ID: text}}
	case "accept", "refuse":
		if !exists {
			return reply("missing")
		}
		if v.Status != "pending" {
			return reply("conflict")
		}
		v.Status = "accepted"
		if c.Op == "refuse" {
			v.Status, v.Reason = "rejected", c.Kind
		}
	default:
		return reply("unknown")
	}
	entries[c.ID] = v
	next, err := json.Marshal(entries)
	if err != nil {
		panic(err)
	}
	return next, wire.Result{Code: "ok"}
}
