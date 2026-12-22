package continuity

import (
	"strconv"

	"network/group/continuity/internal/claims"
	"network/group/continuity/internal/insurance"
	"network/wire"
)

// Cover processes one command against the policy and claims register.
func Cover(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact(previous, "cover", insurance.New, func(p *insurance.Portfolio) (map[string]string, string) {
		return coverCommand(claims.Service{Portfolio: p, Peers: gateway{call}}, c)
	})
}

func coverCommand(s claims.Service, c wire.Command) (map[string]string, string) {
	switch c.Op {
	case "advance":
		return nil, s.Advance(int64(c.Day))
	case "quote":
		terms := insurance.Terms{Unit: c.Site, Underwriter: c.Actor, Limit: int64(c.Amount), Share: int64(c.Tax), Deductible: int64(c.Units)}
		return nil, s.Quote(c.ID, terms)
	case "bind":
		return nil, s.Bind(c.ID, c.Actor, c.Ref, int64(c.Day))
	case "lapse":
		return nil, s.Lapse(c.ID)
	case "notify":
		return nil, s.Notify(c.ID, c.Ref, c.Key, c.Actor)
	case "adjust":
		return nil, s.Adjust(c.ID, c.Actor, int64(c.Amount))
	case "respond":
		return nil, s.Respond(c.ID, c.Actor, c.Kind)
	case "arbitrate":
		return nil, s.Arbitrate(c.ID, c.Actor, c.Kind)
	case "withdraw":
		return nil, s.Withdraw(c.ID, c.Actor)
	case "authorize":
		return nil, s.Authorize(c.ID, c.Actor, c.Ref)
	case "clear":
		return nil, s.Clear(c.ID)
	case "apply":
		return nil, s.Apply(c.ID, c.Ref)
	case "close":
		return nil, s.Close(c.ID)
	default:
		return coverRead(s.Portfolio, c)
	}
}

func coverRead(p *insurance.Portfolio, c wire.Command) (map[string]string, string) {
	switch c.Op {
	case "policy":
		policy := p.Policies[c.ID]
		if policy == nil {
			return nil, "missing"
		}
		return row(c.ID, policy.Unit, policy.Underwriter, policy.Limit, policy.Share, policy.Deductible, policy.Status, policy.Start, policy.End)
	case "exposure":
		if p.Policies[c.ID] == nil {
			return nil, "missing"
		}
		e := p.Exposure(c.ID)
		return row(c.ID, e.Reserved, e.Paid, e.Available)
	case "statement":
		summary, code := p.Statement(c.ID)
		if code != "" {
			return nil, code
		}
		return row(c.ID, summary.Claims, summary.Denied, summary.Paid, summary.Unused, summary.Loss)
	case "claim", "loss", "payments", "history":
		claim := p.Claims[c.ID]
		if claim == nil {
			return nil, "missing"
		}
		return claimRead(claim, c)
	default:
		return nil, "unknown"
	}
}

func claimRead(claim *insurance.Claim, c wire.Command) (map[string]string, string) {
	switch c.Op {
	case "claim":
		return row(c.ID, claim.Policy, claim.Event, claim.Claimant, claim.Status, claim.Adjuster(), claim.Reserved, claim.Paid, len(claim.History))
	case "loss":
		f := claim.Finding
		return row(c.ID, f.Asset, f.Opened, f.Closed, f.Cost, f.Loss)
	case "payments":
		rows := map[string]string{}
		for id, amount := range claim.Payments {
			rows[id] = strconv.FormatInt(amount, 10)
		}
		return rows, ""
	case "history":
		rows := map[string]string{}
		for i, a := range claim.History {
			rows[strconv.Itoa(i+1)] = columns(a.Adjuster, a.Allowed, a.CalculatedShare, a.Reserved)
		}
		return rows, ""
	default:
		return nil, "unknown"
	}
}
