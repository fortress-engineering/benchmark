package main

import (
	"network/group/border"
	"network/group/capital"
	"network/group/continuity"
	"network/group/energy"
	"network/group/finance"
	"network/group/projects"
	"network/group/records"
	"network/group/reporting"
	"network/group/workforce"
	"network/wire"
	"strings"
)

func init() {
	wire.Extend(map[string]wire.Handler{
		"metering":      energy.Metering,
		"grid":          energy.Grid,
		"outage":        continuity.Outage,
		"cover":         continuity.Cover,
		"project":       projects.Project,
		"assets":        projects.Assets,
		"filing":        records.Filing,
		"disclosure":    records.Disclosure,
		"bureau":        bureau,
		"factor":        capital.Factor,
		"control":       capital.Control,
		"roster":        workforce.Roster,
		"payroll":       workforce.Payroll,
		"customs":       border.Customs,
		"transit":       border.Transit,
		"recognition":   reporting.Recognition,
		"consolidation": reporting.Consolidation,
		"charter":       finance.Charter,
		"treasury":      finance.Treasury,
		"switchboard":   switchboard,
	}, deny, permit, func(name string, r wire.Result) bool { return name == "switchboard" && r.Code == "rejected" })
}

func deny(from, to string, c wire.Command) bool {
	switch to {
	case "bureau":
		return c.Op == "receive" && from != "filing"
	case "warehouse":
		if c.Op == "receive" && strings.HasPrefix(c.ID, "B~") {
			return from != "customs"
		}
		if (c.Op == "reserve" || c.Op == "dispatch" || c.Op == "cancel") && strings.HasPrefix(c.ID, "T~") {
			return from != "transit"
		}
	case "charter":
		if c.Op == "sign" {
			return from == "" || c.Key != from
		}
	case "switchboard":
		if c.Op == "commit" || c.Op == "reverse" || c.Op == "find" {
			return from != "treasury"
		}
	}
	return false
}

func permit(from, to string, c wire.Command) bool {
	switch from {
	case "metering":
		return to == "outage" && c.Op == "facility"
	case "grid":
		return (to == "treasury" && c.Op == "wire") || (to == "metering" && c.Op == "consumption") || (to == "charter" && (c.Op == "unit" || c.Op == "sign"))
	case "outage":
		return (to == "roster" && c.Op == "credential") || (to == "assets" && c.Op == "register")
	case "cover":
		return (to == "treasury" && c.Op == "wire") || (to == "outage" && c.Op == "finding") || (to == "charter" && (c.Op == "unit" || c.Op == "sign"))
	case "project":
		return (to == "roster" && c.Op == "record") || (to == "treasury" && c.Op == "wire") || (to == "plant" && c.Op == "entry") || (to == "charter" && (c.Op == "unit" || c.Op == "sign"))
	case "assets":
		return (to == "charter" && c.Op == "sign") || (to == "project" && c.Op == "certificate")
	case "filing":
		return (to == "charter" && (c.Op == "sign" || c.Op == "unit")) || (to == "payroll" && c.Op == "summary") || (to == "customs" && c.Op == "declaration") || (to == "control" && c.Op == "register") || (to == "factor" && c.Op == "exposure") || (to == "bureau" && (c.Op == "receive" || c.Op == "status"))
	case "disclosure":
		return (to == "charter" && (c.Op == "sign" || c.Op == "unit")) || (to == "filing" && (c.Op == "filing" || c.Op == "payload"))
	case "factor":
		return (to == "charter" && (c.Op == "sign" || c.Op == "unit")) || (to == "sales" && c.Op == "receivable") || (to == "treasury" && c.Op == "wire")
	case "control":
		return (to == "charter" && c.Op == "sign") || (to == "treasury" && c.Op == "wire") || (to == "factor" && (c.Op == "loan" || c.Op == "recovery")) || ((to == "customs" || to == "payroll") && c.Op == "payment")
	case "roster":
		return to == "charter" && (c.Op == "unit" || c.Op == "sign")
	case "payroll":
		return (to == "roster" && (c.Op == "worker" || c.Op == "week" || c.Op == "record")) || (to == "charter" && c.Op == "sign") || (to == "treasury" && c.Op == "wire")
	case "customs":
		return (to == "charter" && (c.Op == "sign" || c.Op == "unit")) || (to == "treasury" && c.Op == "wire") || (to == "warehouse" && c.Op == "receive" && strings.HasPrefix(c.ID, "B~"))
	case "transit":
		return (to == "charter" && c.Op == "sign") || (to == "customs" && (c.Op == "delivery" || c.Op == "item" || c.Op == "declaration")) || (to == "warehouse" && strings.HasPrefix(c.ID, "T~") && (c.Op == "cancel" || c.Op == "reserve" || c.Op == "dispatch"))
	case "recognition":
		return (to == "charter" && (c.Op == "sign" || c.Op == "receipt" || c.Op == "unit")) || (to == "sales" && c.Op == "receivable") || (to == "subscription" && c.Op == "invoice") || (to == "treasury" && c.Op == "wire")
	case "consolidation":
		return (to == "charter" && c.Op == "sign") || (to == "recognition" && (c.Op == "owner" || c.Op == "roll" || c.Op == "origin"))
	case "treasury":
		return to == "charter" && (c.Op == "unit" || c.Op == "sign") || to == "switchboard" && (c.Op == "commit" || c.Op == "reverse" || c.Op == "find" || c.Op == "record")
	}
	return false
}
