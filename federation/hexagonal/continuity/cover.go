package continuity

import (
	"fmt"
	"network/group/continuity/internal/insurance"
	"network/wire"
	"strconv"
)

// Cover handles one underwriting or claims command.
func Cover(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return snapshot("cover/1", previous, insurance.New, func(b *insurance.Book) (map[string]string, string) {
		return coverCommand(b, c, peer(call))
	})
}

func coverCommand(b *insurance.Book, c wire.Command, p peer) (map[string]string, string) {
	switch c.Op {
	case "advance":
		return nil, b.Advance(int64(c.Day))
	case "quote":
		return nil, b.Quote(c.ID, c.Site, c.Actor, int64(c.Amount), int64(c.Tax), int64(c.Units), p)
	case "bind":
		return nil, b.Bind(c.ID, c.Actor, c.Ref, int64(c.Day), p)
	case "lapse":
		return nil, b.Lapse(c.ID)
	case "close":
		return nil, b.Close(c.ID)
	case "notify":
		return nil, b.Notify(c.ID, c.Ref, c.Key, c.Actor, p)
	case "adjust":
		return nil, b.Adjust(c.ID, c.Actor, int64(c.Amount))
	case "respond":
		return nil, b.Respond(c.ID, c.Actor, c.Kind)
	case "arbitrate":
		return nil, b.Arbitrate(c.ID, c.Actor, c.Kind)
	case "withdraw":
		return nil, b.Withdraw(c.ID, c.Actor)
	case "authorize":
		return nil, b.Authorize(c.ID, c.Actor, c.Ref, p)
	case "clear":
		return nil, b.Clear(c.ID)
	case "apply":
		return nil, b.Apply(c.ID, c.Ref, p)
	case "policy":
		policy := b.Policies[c.ID]
		if policy == nil {
			return nil, "missing"
		}
		return row(c.ID, "%s:%s:%d:%d:%d:%s:%d:%d", policy.Unit, policy.Underwriter, policy.Limit, policy.Share, policy.Deductible, policy.Status, policy.Start, policy.End)
	case "exposure":
		x, code := b.Exposure(c.ID)
		if code != "" {
			return nil, code
		}
		return row(c.ID, "%d:%d:%d", x.Reserved, x.Paid, x.Available)
	case "statement":
		s, code := b.Statement(c.ID)
		if code != "" {
			return nil, code
		}
		return row(c.ID, "%d:%d:%d:%d:%d", s.Claims, s.Denied, s.Paid, s.Unused, s.Loss)
	case "claim", "history", "payments", "loss":
		return claimRows(c.ID, c.Op, b.Claims[c.ID])
	default:
		return nil, "unknown"
	}
}

func claimRows(id, op string, c *insurance.Claim) (map[string]string, string) {
	if c == nil {
		return nil, "missing"
	}
	switch op {
	case "claim":
		return row(id, "%s:%s:%s:%s:%s:%d:%d:%d", c.Policy, c.Event, c.Claimant, c.Status, optional(c.Adjuster()), c.Reserved, c.Paid, len(c.History))
	case "loss":
		f := c.Finding
		return row(id, "%s:%d:%d:%d:%d", f.Asset, f.Opened, f.Closed, f.Cost, f.Loss)
	case "history":
		rows := map[string]string{}
		for i, a := range c.History {
			rows[strconv.Itoa(i+1)] = fmt.Sprintf("%s:%d:%d:%d", a.Adjuster, a.Allowed, a.Calculated, a.Reserved)
		}
		return rows, ""
	case "payments":
		rows := map[string]string{}
		for ref, principal := range c.Payments {
			rows[ref] = strconv.FormatInt(principal, 10)
		}
		return rows, ""
	default:
		return nil, "unknown"
	}
}
