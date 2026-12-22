package domain

type FreightClaim struct {
	Cargo, Filer, Status, Insurer string
	Deductible, Claimed, Recovery int
}

func (c *Cargo) File(id string, j *Journey, claim *FreightClaim, today int) Fault {
	cost, f := c.Cost(j)
	if f != "" {
		return f
	}
	if c.Claim != "" {
		return "duplicate"
	}
	if claim.Filer == j.Driver || claim.Filer == j.Receiver {
		return Forbidden
	}
	if claim.Deductible < 0 || claim.Deductible > 1_000_000 {
		return Invalid
	}
	if cost.Exposure() <= claim.Deductible {
		return "excluded"
	}
	if today > c.Discharge+30 {
		return "late"
	}
	claim.Status, claim.Claimed = "filed", cost.Exposure()-claim.Deductible
	c.Claim = id
	return ""
}

func (claim *FreightClaim) Settle(actor string, recovery int) Fault {
	if claim.Status != "filed" {
		return Conflict
	}
	if actor == claim.Filer {
		return Forbidden
	}
	if recovery < 0 || recovery > claim.Claimed {
		return Invalid
	}
	claim.Status, claim.Insurer, claim.Recovery = "settled", actor, recovery
	return ""
}
