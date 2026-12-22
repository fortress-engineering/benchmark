package adapter

import (
	"encoding/json"
	"network/internal/application"
	"network/internal/domain"
	"network/wire"
	"strings"
)

type subscriptionPeers struct{ gateway }

func (p subscriptionPeers) Entitlement(order string) (string, int, domain.Fault) {
	return (depotPeers{p.gateway}).Entitlement(order)
}

func (p subscriptionPeers) Device(serial string) (string, string, bool, domain.Fault) {
	rows, f := p.request("service", wire.Command{Op: "device", ID: serial})
	if f != "" {
		return "", "", false, f
	}
	fields := strings.Split(rows[serial], ":")
	if len(fields) != 9 {
		return "", "", false, domain.Disputed
	}
	return fields[0], fields[2], fields[5] == "active", ""
}

func (p subscriptionPeers) FundReceipt(invoice string, amount int) domain.Fault {
	_, f := p.request("merchant", wire.Command{Op: "fund", ID: "U~" + invoice, Amount: amount})
	return f
}

func Subscription(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := application.NewSubscriptions()
	if previous != nil {
		if err := json.Unmarshal(previous, s); err != nil {
			panic(err)
		}
	}
	cmd := application.SubscriptionCommand{
		Command: application.Command{Op: c.Op, ID: c.ID, Ref: c.Ref, SKU: c.SKU, Actor: c.Actor, Day: c.Day, Units: c.Units, Amount: c.Amount, Tax: c.Tax},
		Key:     c.Key,
	}
	r := s.Handle(cmd, subscriptionPeers{gateway{call}})
	if r.Fault != "" {
		return previous, wire.Result{Code: string(r.Fault)}
	}
	reply := wire.Result{Code: "ok"}
	if r.View != nil {
		reply.Rows = map[string]string{r.Key: presentSubscription(r.View, c.Version)}
		return previous, reply
	}
	next, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return next, reply
}
